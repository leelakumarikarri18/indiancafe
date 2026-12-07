package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Redis REST store: all mutable cloud state is shared between instances.
// One Redis hash stores the small café's records; sessions and rate limits use TTLs.
type remoteStore struct {
	endpoint, token, prefix string
	client                  *http.Client
}

func newRemote(endpoint, token, prefix string) (*remoteStore, error) {
	u, e := url.Parse(endpoint)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || token == "" || strings.ContainsAny(token, "\r\n") {
		return nil, errors.New("Configure a valid HTTPS Redis REST URL and token")
	}
	if prefix == "" {
		prefix = "indiancafe:v1"
	}
	return &remoteStore{strings.TrimRight(endpoint, "/"), token, prefix, &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (s *remoteStore) key(k string) string { return s.prefix + ":" + k }
func (s *remoteStore) cmd(out any, args ...string) error {
	b, e := json.Marshal(args)
	if e != nil {
		return e
	}
	r, e := http.NewRequest(http.MethodPost, s.endpoint, bytes.NewReader(b))
	if e != nil {
		return e
	}
	r.Header.Set("Authorization", "Bearer "+s.token)
	r.Header.Set("Content-Type", "application/json")
	res, e := s.client.Do(r)
	if e != nil {
		return errors.New("Storage connection failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("Storage HTTP %d", res.StatusCode)
	}
	var response struct {
		Result json.RawMessage `json:"result"`
		Error  string          `json:"error"`
	}
	if e = json.NewDecoder(io.LimitReader(res.Body, 32<<20)).Decode(&response); e != nil || response.Error != "" || len(response.Result) == 0 {
		return errors.New("Storage response invalid")
	}
	return json.Unmarshal(response.Result, out)
}
func (s *remoteStore) insert(rec Record) error {
	b, e := json.Marshal(rec)
	if e != nil {
		return e
	}
	var n int
	return s.cmd(&n, "HSETNX", s.key("records"), rec.ID, string(b))
}
func (s *remoteStore) list() ([]Record, error) {
	var values []string
	if e := s.cmd(&values, "HVALS", s.key("records")); e != nil {
		return nil, e
	}
	out := make([]Record, 0, len(values))
	for _, v := range values {
		var r Record
		if e := json.Unmarshal([]byte(v), &r); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, nil
}
func (s *remoteStore) get(id string) (Record, string, bool, error) {
	var raw *string
	var r Record
	e := s.cmd(&raw, "HGET", s.key("records"), id)
	if e != nil || raw == nil {
		return r, "", false, e
	}
	e = json.Unmarshal([]byte(*raw), &r)
	return r, *raw, e == nil, e
}
func (s *remoteStore) update(rec Record, old string) (bool, error) {
	b, e := json.Marshal(rec)
	if e != nil {
		return false, e
	}
	var n int
	e = s.cmd(&n, "EVAL", `if redis.call('HGET',KEYS[1],ARGV[1]) == ARGV[2] then redis.call('HSET',KEYS[1],ARGV[1],ARGV[3]); return 1 else return 0 end`, "1", s.key("records"), rec.ID, old, string(b))
	return n == 1, e
}
func (s *remoteStore) delete(id string) (bool, error) {
	var n int
	e := s.cmd(&n, "HDEL", s.key("records"), id)
	return n == 1, e
}
func (s *remoteStore) session(hash string) (bool, error) {
	if hash == "" {
		return false, nil
	}
	var v *string
	e := s.cmd(&v, "GET", s.key("session:"+hash))
	return v != nil && *v == "1", e
}
func (s *remoteStore) login(hash string) error {
	var v string
	return s.cmd(&v, "SET", s.key("session:"+hash), "1", "EX", "28800")
}
func (s *remoteStore) logout(hash string) error {
	if hash == "" {
		return nil
	}
	var n int
	return s.cmd(&n, "DEL", s.key("session:"+hash))
}
func (s *remoteStore) rate(key string, max int) (bool, error) {
	var n int
	e := s.cmd(&n, "EVAL", `local n=redis.call('INCR',KEYS[1]); if n==1 then redis.call('EXPIRE',KEYS[1],900) end; return n`, "1", s.key("rate:"+digest(key)))
	return n <= max, e
}

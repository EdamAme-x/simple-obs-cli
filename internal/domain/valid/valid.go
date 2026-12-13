// Package valid declares obs-cli's validation rules once, as struct tags, on
// top of go-playground/validator. Domain types tag their fields; callers use
// Struct and get one readable error naming every invalid field.
//
// Custom tags:
//
//	semver    full semantic version (v1.2.3, v1.2.3-rc.1; "v" optional)
//	platform  release asset key: <os>_<arch> in lower case (linux_amd64)
//	wsurl     ws:// or wss:// URL with a host
//	duration  Go duration greater than zero (5s, 500ms)
package valid

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/go-playground/validator/v10"
	"golang.org/x/mod/semver"
)

var platformRe = regexp.MustCompile(`^[a-z0-9]+_[a-z0-9]+$`)

// IsSemver reports whether v is a full semantic version without build metadata.
func IsSemver(v string) bool {
	if v != "" && !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return semver.IsValid(v) && semver.Canonical(v) == v
}

// IsWSURL reports whether s is a ws:// or wss:// URL with a host.
func IsWSURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "ws" || u.Scheme == "wss") && u.Host != "" && u.Hostname() != ""
}

// IsDuration reports whether s is a Go duration greater than zero.
func IsDuration(s string) bool {
	d, err := time.ParseDuration(s)
	return err == nil && d > 0
}

var custom = map[string]func(string) bool{
	"semver":   IsSemver,
	"platform": platformRe.MatchString,
	"wsurl":    IsWSURL,
	"duration": IsDuration,
}

// hints explain a failed tag to people; the tag name is the fallback.
var hints = map[string]string{
	"required":            "is required",
	"min":                 "needs at least %s item(s)",
	"len":                 "must be %s characters",
	"hexadecimal":         "must be hexadecimal",
	"http_url":            "must be an http(s) URL",
	"datetime":            "must be a time like %s",
	"semver":              "must be a version like v1.2.3",
	"platform":            "must look like linux_amd64",
	"wsurl":               "must be a ws:// or wss:// URL",
	"wsurl|hostname_port": "must be a ws:// or wss:// URL, or host:port",
	"duration":            "must be a positive duration like 5s or 500ms",
}

// The validator caches struct metadata, so it is built once, on first use.
var instance = sync.OnceValue(func() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		for _, key := range []string{"json", "toml"} {
			if name, _, _ := strings.Cut(f.Tag.Get(key), ","); name != "" && name != "-" {
				return name
			}
		}
		return f.Name
	})
	for tag, fn := range custom {
		if err := v.RegisterValidation(tag, func(fl validator.FieldLevel) bool { return fn(fl.Field().String()) }); err != nil {
			panic(err) // programming error: invalid tag name
		}
	}
	return v
})

// Error lists every invalid field of a value.
type Error struct {
	What   string  // e.g. "manifest"
	Fields []Field // in declaration order
}

// Field is one invalid field.
type Field struct {
	Path    string // e.g. assets[linux_amd64].sha256
	Rule    string // the failed tag
	Message string
}

func (e *Error) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Path + " " + f.Message
	}
	return e.What + ": " + strings.Join(parts, "; ")
}

// Struct validates v (a struct or pointer to one) against its tags.
func Struct(what string, v any) error {
	return convert(what, instance().Struct(v))
}

// Var validates a single value against tag rules, e.g. Var("url", s, "wsurl").
func Var(what string, v any, rules string) error {
	return convert(what, instance().Var(v, rules))
}

func convert(what string, err error) error {
	var ves validator.ValidationErrors
	if err == nil || !errors.As(err, &ves) {
		return err
	}
	out := &Error{What: what}
	for _, fe := range ves {
		msg := fe.Tag()
		if h, ok := hints[fe.Tag()]; ok {
			msg = h
			if strings.Contains(h, "%s") {
				msg = fmt.Sprintf(h, fe.Param())
			}
		}
		if v := fe.Value(); v != nil && !isZero(v) && fe.Tag() != "required" && !secret(fe.Field()) {
			msg += fmt.Sprintf(" (got %q)", fmt.Sprint(v))
		}
		out.Fields = append(out.Fields, Field{Path: path(fe.Namespace()), Rule: fe.Tag(), Message: msg})
	}
	return out
}

// path drops the root type name: Manifest.assets[x].url -> assets[x].url.
func path(ns string) string {
	if _, rest, ok := strings.Cut(ns, "."); ok {
		return rest
	}
	return ns
}

func isZero(v any) bool {
	rv := reflect.ValueOf(v)
	return !rv.IsValid() || rv.IsZero()
}

// secret fields never have their value echoed in errors.
func secret(field string) bool {
	f := strings.ToLower(field)
	return strings.Contains(f, "password") || strings.Contains(f, "token") || strings.Contains(f, "secret")
}

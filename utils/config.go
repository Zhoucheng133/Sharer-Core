package utils

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

type Config struct {
	Users     []User
	ReadOnly  bool
	DAVAtRoot bool
}

type User struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	ReadOnly bool   `json:"readonly,omitempty"`
	Root     string `json:"root,omitempty"`
}

// ParseUsers is shared by the C interface and the SHARER_USERS environment variable.
func ParseUsers(raw string) ([]User, error) {
	if raw == "" {
		return nil, nil
	}
	var users []User
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&users) != nil || users == nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("users must be a JSON array of {name,password,readonly?}")
	}
	return users, nil
}

var operations = []string{"upload", "mkdir", "rename", "copy", "move", "delete"}

type account struct {
	root        *os.Root
	password    string
	permissions []string
}

func (s *Server) setup(basePath string, cfg Config) error {
	base, err := os.OpenRoot(basePath)
	if err != nil {
		return err
	}
	defer base.Close()
	s.accounts = make(map[string]*account)
	users := cfg.Users
	if len(users) == 0 {
		users = []User{{}}
	} // Anonymous access is exclusive to an empty user list.
	for _, user := range users {
		if len(cfg.Users) > 0 && (strings.TrimSpace(user.Name) == "" || user.Password == "" || s.accounts[user.Name] != nil) {
			return errors.New("each user needs a unique, non-empty name and a password")
		}
		perms := operations
		if cfg.ReadOnly || user.ReadOnly {
			perms = []string{}
		}
		root, err := openDirectory(base, user.Root)
		if err != nil {
			return fmt.Errorf("root for %q: %w", user.Name, err)
		}
		s.accounts[user.Name] = &account{root, user.Password, perms}
	}
	return nil
}

func openDirectory(base *os.Root, dir string) (*os.Root, error) {
	if dir == "" || dir == "." {
		return base.OpenRoot(".")
	}
	if !validRelative(dir) {
		return nil, errors.New("invalid root")
	}
	if _, err := resolve(base, dir); err != nil {
		return nil, err
	}
	return base.OpenRoot(dir)
}

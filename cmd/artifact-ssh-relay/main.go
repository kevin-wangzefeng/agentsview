// A single-writer SSH relay for the installed AgentsView artifact format.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
	"github.com/gofrs/flock"
	"go.kenn.io/agentsview/internal/artifact"
	"go.kenn.io/agentsview/internal/db"
)

type fileState struct {
	Path   string
	Values map[string]string
}

func (s *fileState) LoadFolderTransportState(_ context.Context, key string) (string, error) {
	return s.Values[key], nil
}
func (s *fileState) SaveFolderTransportState(_ context.Context, key, value string) error {
	s.Values[key] = value
	b, e := json.Marshal(s.Values)
	if e != nil {
		return e
	}
	if e = os.WriteFile(s.Path+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(s.Path+".tmp", s.Path)
}
func loadState(path string) (*fileState, error) {
	s := &fileState{Path: path, Values: map[string]string{}}
	b, e := os.ReadFile(path)
	if e == nil {
		e = json.Unmarshal(b, &s.Values)
	} else if errors.Is(e, os.ErrNotExist) {
		e = nil
	}
	return s, e
}

type emptyIterator struct{}

func (emptyIterator) Next(context.Context, int) ([]artifact.Entry, error) { return nil, io.EOF }
func (emptyIterator) Close() error                                        { return nil }

type receiveStore struct {
	artifact.ArtifactStore
	Local, Peer string
	Coordinator *artifact.StoreImportCoordinator
}

func (s *receiveStore) Entries(ctx context.Context, origin string, kind artifact.Kind) (artifact.EntryIterator, error) {
	if origin == s.Local {
		return emptyIterator{}, nil
	}
	return s.ArtifactStore.Entries(ctx, origin, kind)
}
func (s *receiveStore) RecordTransportChanged(ctx context.Context, e artifact.Entry) error {
	if e.Ref.Origin != s.Peer {
		return fmt.Errorf("unexpected peer origin %q", e.Ref.Origin)
	}
	return s.Coordinator.RecordChanged(ctx, e)
}
func configuredAlias(dir string) (string, error) {
	var c struct {
		Alias string `toml:"local_machine_alias"`
	}
	_, e := toml.DecodeFile(filepath.Join(dir, "config.toml"), &c)
	if e == nil && c.Alias == "" {
		e = errors.New("local_machine_alias is required in config.toml")
	}
	return c.Alias, e
}
func relay(ctx context.Context, mode, dir, target, statePath, peer string) (err error) {
	alias, err := configuredAlias(dir)
	if err != nil {
		return err
	}
	var database *db.DB
	if mode == "receive" {
		if peer == "" || peer == alias {
			return errors.New("a different peer origin is required")
		}
		lock := flock.New(filepath.Join(dir, "db.write.lock"))
		ok, e := lock.TryLock()
		if e != nil {
			return e
		}
		if !ok {
			return errors.New("archive writer is running; stop the receiver service first")
		}
		defer lock.Unlock()
		database, err = db.OpenIsolated(ctx, filepath.Join(dir, "sessions.db"))
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, database.Close()) }()
		adopted, e := database.LocalMachineAlias(ctx)
		if e != nil {
			return e
		}
		if adopted != alias {
			return errors.New("configured alias differs from archive identity")
		}
	} else if mode != "publish" {
		return errors.New("mode must be publish or receive")
	}
	repository, err := artifact.OpenExistingRepository(ctx, filepath.Join(dir, "artifacts"))
	if mode == "receive" && errors.Is(err, os.ErrNotExist) {
		repository, err = artifact.OpenRepository(ctx, dir)
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, repository.Close()) }()
	state, err := loadState(statePath)
	if err != nil {
		return err
	}
	transport, err := artifact.OpenFolderTransport(target, artifact.FolderTransportOptions{ForbiddenRoots: []string{dir}, MaxObjects: 16384, MaxBytes: 512 << 20, StateStore: state})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, transport.Close()) }()
	var store artifact.ArtifactStore = repository.Content()
	var coordinator *artifact.StoreImportCoordinator
	if mode == "receive" {
		r := &receiveStore{ArtifactStore: store, Local: alias, Peer: peer}
		coordinator = artifact.NewStoreImportCoordinator(database, r, alias)
		r.Coordinator = coordinator
		store = r
	}
	for round := 1; round <= 1024; round++ {
		exchanged, e := transport.Exchange(ctx, store, alias)
		if e != nil {
			return e
		}
		if mode == "receive" && exchanged.Published != 0 {
			return errors.New("receive-only relay attempted publication")
		}
		imported := artifact.ImportResult{}
		if coordinator != nil {
			for {
				r, e := coordinator.Finalize(ctx)
				if e != nil {
					return e
				}
				imported.Sessions += r.Sessions
				imported.Messages += r.Messages
				imported.Quarantined += r.Quarantined
				if r.Deferred > 0 {
					return fmt.Errorf("artifact import deferred %d sessions", r.Deferred)
				}
				if !r.More {
					break
				}
			}
		}
		if exchanged.Quarantined+imported.Quarantined > 0 {
			return errors.New("artifact quarantine requires investigation")
		}
		if e = json.NewEncoder(os.Stdout).Encode(map[string]any{"mode": mode, "round": round, "published": exchanged.Published, "received": exchanged.Received, "sessions": imported.Sessions, "messages": imported.Messages, "more": exchanged.More}); e != nil {
			return e
		}
		if !exchanged.More {
			return nil
		}
	}
	return errors.New("relay continuation limit exceeded")
}
func main() {
	mode := flag.String("mode", "", "publish or receive")
	dir := flag.String("data-dir", "", "archive data directory")
	target := flag.String("target", "", "relay folder")
	state := flag.String("state", "", "relay continuation file")
	peer := flag.String("peer", "", "expected sending alias")
	flag.Parse()
	if *dir == "" || *target == "" || *state == "" {
		fmt.Fprintln(os.Stderr, "data-dir, target and state are required")
		os.Exit(64)
	}
	if err := relay(context.Background(), *mode, *dir, *target, *state, *peer); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

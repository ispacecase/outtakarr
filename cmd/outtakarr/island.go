package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ispacecase/outtakarr/internal/server"
	"github.com/ispacecase/outtakarr/internal/tale"
)

const islandHelp = `An island is a small text file: a place in the game that anybody can write.

  outtakarr island my-island.txt     look it over, and put it in the game
  outtakarr island                   what is out there already

How to write one: https://github.com/ispacecase/outtakarr/blob/main/docs/islands.md
`

var fileName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}\.txt$`)

func island(args []string) error {
	to := filepath.Join(dataDir(), "islands")
	if len(args) == 0 {
		fmt.Print(islandHelp)
		is, wrong := server.Isles(to)
		for _, x := range is {
			fmt.Printf("\n%s, by %s", x.Name, x.By)
		}
		if len(is) > 0 {
			fmt.Println()
		}
		return errors.Join(wrong...)
	}
	name := strings.ReplaceAll(strings.ToLower(filepath.Base(args[0])), " ", "-")
	if !fileName.MatchString(name) {
		return errors.New("give the file a plain name, like my-island.txt")
	}
	b, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	if len(b) > server.IsleMost {
		return errors.New("that is too long for an island")
	}
	x, err := tale.ReadIsle(strings.TrimSuffix(name, ".txt"), string(b))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(to, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(to, name), b, 0o600); err != nil {
		return err
	}
	fmt.Printf("%s is out there now, with %d places on it. A boat finds it sooner or later.\n", x.Name, len(x.Rooms))
	return nil
}

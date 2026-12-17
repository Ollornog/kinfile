// Package config reads kinfile.yaml and fills in defaults.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// FileName is the name of the configuration file in the archive root.
const FileName = "kinfile.yaml"

// Dirs holds the configurable folder names, relative to the archive root.
type Dirs struct {
	People   string `yaml:"people"`
	Families string `yaml:"families"`
	Sources  string `yaml:"sources"`
	Research string `yaml:"research"`
	Context  string `yaml:"context"`
	Output   string `yaml:"output"`
	Archive  string `yaml:"archive"`
	// OutputInternal and OutputPublic may also be given here instead of top level.
	OutputInternal string `yaml:"output_internal"`
	OutputPublic   string `yaml:"output_public"`
}

// Lint holds settings for text checks.
type Lint struct {
	ForbiddenChars []string `yaml:"forbidden_chars"`
}

// Place is one entry of the gazetteer (the places: section): where a place name lies.
type Place struct {
	Lat *float64 `yaml:"lat"`
	Lon *float64 `yaml:"lon"`
	// Aliases are further spellings that mean the same place (old names, abbreviations).
	Aliases []string `yaml:"aliases"`
}

// Config is the parsed kinfile.yaml.
type Config struct {
	Title          string `yaml:"title"`
	Lang           string `yaml:"lang"`
	RootPerson     string `yaml:"root_person"`
	Dirs           Dirs   `yaml:"dirs"`
	OutputInternal string `yaml:"output_internal"`
	OutputPublic   string `yaml:"output_public"`
	ReportFile     string `yaml:"report_file"`
	Lint           Lint   `yaml:"lint"`
	// PhotoDirs are the folder names inside a person folder that hold photos.
	PhotoDirs []string `yaml:"photo_dirs"`
	// OriginalDir is the folder inside a source folder that holds unchanged files.
	OriginalDir string `yaml:"original_dir"`
	// DerivedDirs are folders inside a source folder with derived files (crops, edits).
	DerivedDirs []string `yaml:"derived_dirs"`
	// Places is the gazetteer: place name (as written in the events) to coordinates. Places without an entry are
	// not drawn on the map page.
	Places map[string]Place `yaml:"places"`
}

// Default returns a configuration with all defaults set.
func Default() Config {
	var c Config
	c.applyDefaults()
	return c
}

func (c *Config) applyDefaults() {
	def := func(s *string, v string) {
		if *s == "" {
			*s = v
		}
	}
	def(&c.Title, "Family archive")
	def(&c.Lang, "en")
	if c.Lang != "de" && c.Lang != "en" {
		c.Lang = "en"
	}
	def(&c.Dirs.People, "people")
	def(&c.Dirs.Families, "families")
	def(&c.Dirs.Sources, "sources")
	def(&c.Dirs.Research, "research")
	def(&c.Dirs.Context, "context")
	def(&c.Dirs.Output, "output")
	def(&c.Dirs.Archive, "archive")
	def(&c.OutputInternal, c.Dirs.OutputInternal)
	def(&c.OutputPublic, c.Dirs.OutputPublic)
	def(&c.OutputInternal, "internal")
	def(&c.OutputPublic, "public")
	def(&c.ReportFile, "FINDINGS.md")
	def(&c.OriginalDir, "original")
	if len(c.PhotoDirs) == 0 {
		c.PhotoDirs = []string{"photos", "fotos"}
	}
	if len(c.DerivedDirs) == 0 {
		c.DerivedDirs = []string{"excerpts", "ausschnitt"}
	}
}

// Load reads <root>/kinfile.yaml. A missing file yields the defaults.
func Load(root string) (Config, error) {
	var c Config
	b, err := os.ReadFile(filepath.Join(root, FileName))
	if errors.Is(err, os.ErrNotExist) {
		c.applyDefaults()
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %w", FileName, err)
	}
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return c, fmt.Errorf("%s: %w", FileName, err)
	}
	return c, nil
}

// validate rejects folder names that would escape the archive root.
func (c *Config) validate() error {
	for _, d := range []string{c.Dirs.People, c.Dirs.Families, c.Dirs.Sources, c.Dirs.Research,
		c.Dirs.Context, c.Dirs.Output, c.Dirs.Archive, c.OutputInternal, c.OutputPublic, c.ReportFile} {
		if filepath.IsAbs(d) || d == "." || d == ".." || !filepath.IsLocal(d) {
			return fmt.Errorf("folder or file name %q must be a plain relative name inside the archive", d)
		}
	}
	for name, pl := range c.Places {
		if pl.Lat == nil || pl.Lon == nil || *pl.Lat < -90 || *pl.Lat > 90 || *pl.Lon < -180 || *pl.Lon > 180 {
			return fmt.Errorf("places: %q needs lat (-90..90) and lon (-180..180)", name)
		}
	}
	return nil
}

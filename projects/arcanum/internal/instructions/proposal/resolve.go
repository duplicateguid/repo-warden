package proposal

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
)

// maxLinks is how many symlinks are followed for one path, as on Linux.
const maxLinks = 40

const separator = string(filepath.Separator)

// location is a file that W-2 allows to be changed.
type location struct {
	// base is the root of the repository or tool's directory it is in, and rel the
	// way from there. Neither has links in it.
	base, rel string
	// repo is where the repository is tracked whose checkout holds it, or empty.
	repo string
}

func (l location) path() string { return filepath.Join(l.base, l.rel) }

// follow follows rel from base, a directory with no links in its path. The end
// need not exist. What is there has the names from diskName in real and links, and
// what is not has those of rel. links are the paths of the symlinks on the way,
// each with no links before its last part.
func follow(base, rel string) (real string, links []string, err error) {
	real = base
	todo := strings.Split(rel, separator)
	for len(todo) > 0 {
		name := todo[0]
		todo = todo[1:]
		if name == "" || name == "." {
			continue
		}
		if name == ".." {
			real = filepath.Dir(real)
			continue
		}
		next, info, err := lookUp(real, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return missing(next, todo, links)
		case err != nil:
			return "", nil, err
		case info.Mode()&fs.ModeSymlink != 0:
			links = append(links, next)
			if real, todo, err = followLink(real, todo, links); err != nil {
				return "", nil, err
			}
		case !info.IsDir() && len(todo) > 0:
			return "", nil, refused("%s is not a directory", next)
		default:
			real = next
		}
	}
	return real, links, nil
}

// followLink puts what the last of links names, which is in the directory dir, in
// front of the parts still to be followed, and says where to go on from.
func followLink(dir string, todo, links []string) (from string, parts []string, err error) {
	link := links[len(links)-1]
	if len(links) > maxLinks {
		return "", nil, refused("%s leads through too many links", link)
	}
	target, err := readlink(link)
	if err != nil {
		return "", nil, refused("%v", err)
	}
	if filepath.IsAbs(target) {
		dir = separator
	}
	return dir, append(strings.Split(target, separator), todo...), nil
}

// missing is where a path leads of which nothing is there from next on.
func missing(next string, rest, links []string) (string, []string, error) {
	for _, name := range rest {
		if name == ".." {
			return "", nil, refused("%s does not exist", next)
		}
	}
	return filepath.Join(append([]string{next}, rest...)...), links, nil
}

// locate finds the file that writing to path changes, and entry, which is the name
// itself: another one when it is a symlink. Both have been checked against W-1
// and W-2.
func (a *area) locate(repoID, path string) (file, entry location, err error) {
	if filepath.Clean(path) != path {
		return location{}, location{}, refused("%q is not a plain path", path)
	}
	check, base, rel, err := a.start(repoID, path)
	if err != nil {
		return location{}, location{}, err
	}
	real, links, err := follow(base, rel)
	if err != nil {
		return location{}, location{}, err
	}
	if file, err = check(real, links); err != nil {
		return location{}, location{}, err
	}
	dir, above, err := follow(base, filepath.Dir(rel))
	if err != nil {
		return location{}, location{}, err
	}
	named, _, err := lookUp(dir, filepath.Base(rel))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return location{}, location{}, err
	}
	entry, err = check(named, above)
	return file, entry, err
}

// checker decides whether the file real may be changed, reached by way of links.
type checker func(real string, links []string) (location, error)

// start says where following path begins, and which rule applies to what it leads
// to: that of a repository, or that of the user's own files.
func (a *area) start(repoID, path string) (check checker, base, rel string, err error) {
	if repoID == "" {
		return a.startUser(path)
	}
	repo, err := a.repo(repoID)
	if err != nil {
		return nil, "", "", err
	}
	rel, ok := below(repo.path, path)
	if !ok {
		rel, ok = below(repo.root, path)
	}
	if !ok || !isInstructionPath(rel) {
		return nil, "", "", refused("%s is not an instruction file of the repository", a.env.Display(path))
	}
	return func(real string, links []string) (location, error) {
		return a.inRepo(repo, real, links)
	}, repo.root, rel, nil
}

func (a *area) startUser(path string) (check checker, base, rel string, err error) {
	for _, dir := range a.tools {
		rel, ok := below(dir.path, path)
		if ok && isInstructionPath(filepath.Join(dir.name, rel)) {
			return a.ofUser, dir.root, rel, nil
		}
	}
	return nil, "", "", refused("%s is not an instruction file in a tool's directory", a.env.Display(path))
}

// inRepo is W-2 for a repository's file: it is in the repository, by links that
// are in it too.
func (a *area) inRepo(repo checkout, real string, links []string) (location, error) {
	for _, link := range links {
		if _, ok := below(repo.root, link); !ok || inGit(link) {
			return location{}, refused("%s leads through a link outside the repository", a.env.Display(real))
		}
	}
	return a.inCheckout(repo, real)
}

// inCheckout checks that real is an instruction file of the repository, and not of
// another one inside it, and not a protected file of a tool.
func (a *area) inCheckout(repo checkout, real string) (location, error) {
	rel, ok := below(repo.root, real)
	if !ok {
		return location{}, refused("%s is outside the repository", a.env.Display(real))
	}
	if !isInstructionPath(rel) {
		return location{}, refused("%s is not an instruction file", a.env.Display(real))
	}
	inner, _ := a.checkoutOf(real)
	if inner.root != repo.root || gitAbove(filepath.Dir(real), repo.root) != "" {
		return location{}, refused("%s is in another repository", a.env.Display(real))
	}
	if err := a.protected(real); err != nil {
		return location{}, err
	}
	return location{base: repo.root, rel: rel, repo: repo.path}, nil
}

// ofUser is W-2 for a file of the user's: it is in a tool's directory, or by a link
// in a tracked repository. A link that a repository holds may lead there too, but
// not out of that repository.
func (a *area) ofUser(real string, links []string) (location, error) {
	for _, link := range links {
		root := a.linkHolder(link)
		if _, ok := below(root, real); root != "" && !ok || inGit(link) {
			return location{}, refused("%s is reached by a link that leaves its repository", a.env.Display(real))
		}
	}
	repo, tracked := a.checkoutOf(real)
	if dir, ok := a.toolDirOf(real); ok {
		rel, _ := below(dir.root, real)
		if err := a.protected(real); err != nil {
			return location{}, err
		}
		return location{base: dir.root, rel: rel, repo: repo.path}, nil
	}
	if len(links) == 0 || !tracked {
		return location{}, refused("%s is neither in a tool's directory nor in a tracked repository", a.env.Display(real))
	}
	return a.inCheckout(repo, real)
}

// linkHolder is the root of the repository that holds the link, or empty where the
// user made it: outside every repository, or in a tool's directory, unless a
// repository inside that directory holds it.
func (a *area) linkHolder(link string) string {
	dir := filepath.Dir(link)
	stop := ""
	if tool, ok := a.toolDirOf(link); ok {
		stop = tool.root
	}
	holder := gitAbove(dir, stop)
	if repo, ok := a.checkoutOf(link); ok && len(repo.root) > max(len(holder), len(stop)) {
		holder = repo.root
	}
	return holder
}

// gitAbove is dir, or the nearest directory above it, that has a .git, looking no
// further than below stop. It is empty if there is none.
func gitAbove(dir, stop string) string {
	for ; dir != stop; dir = filepath.Dir(dir) {
		if _, err := lstat(filepath.Join(dir, gitName)); err == nil {
			return dir
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return ""
}

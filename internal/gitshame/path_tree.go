package gitshame

import (
	"sort"
	"strings"
)

type pathTreeNode struct {
	Path    string
	Name    string
	Depth   int
	IsDir   bool
	Open    bool
	Adds    int
	Deletes int
}

func (n pathTreeNode) Label() string {
	indent := strings.Repeat("  ", n.Depth)
	if !n.IsDir {
		return indent + "    " + n.Name
	}
	if n.Open {
		return indent + "[-] " + n.Name + "/"
	}
	return indent + "[+] " + n.Name + "/"
}

type pathTreeBuildNode struct {
	Name     string
	Path     string
	IsDir    bool
	Adds     int
	Deletes  int
	Children map[string]*pathTreeBuildNode
}

func (m tuiState) pathTreeNodes() []pathTreeNode {
	return buildPathTreeNodes(m.report.Paths, m.expandedPaths, m.pathSortMode)
}

func (m tuiState) pathEntries() []pathTreeNode {
	if m.pathSortMode != pathSortChanges {
		return m.pathTreeNodes()
	}
	nodes := make([]pathTreeNode, 0, len(m.report.Paths))
	for _, p := range m.report.Paths {
		nodes = append(nodes, pathTreeNode{
			Path:    p.Path,
			Name:    p.Path,
			IsDir:   false,
			Adds:    p.Adds,
			Deletes: p.Deletes,
		})
	}
	return nodes
}

func buildPathTreeNodes(paths []pathStats, expanded map[string]struct{}, sortMode int) []pathTreeNode {
	root := &pathTreeBuildNode{Children: map[string]*pathTreeBuildNode{}}
	for _, stats := range paths {
		parts := strings.Split(stats.Path, "/")
		current := root
		for i, part := range parts {
			if part == "" {
				continue
			}
			isLeaf := i == len(parts)-1
			child := current.Children[part]
			if child == nil {
				childPath := part
				if current.Path != "" {
					childPath = current.Path + "/" + part
				}
				child = &pathTreeBuildNode{
					Name:     part,
					Path:     childPath,
					IsDir:    !isLeaf,
					Children: map[string]*pathTreeBuildNode{},
				}
				current.Children[part] = child
			}
			if !isLeaf {
				child.IsDir = true
			}
			child.Adds += stats.Adds
			child.Deletes += stats.Deletes
			current = child
		}
	}

	var visible []pathTreeNode
	appendChildren(&visible, root.Children, expanded, 0, sortMode)
	return visible
}

func appendChildren(visible *[]pathTreeNode, children map[string]*pathTreeBuildNode, expanded map[string]struct{}, depth int, sortMode int) {
	nodes := make([]*pathTreeBuildNode, 0, len(children))
	for _, child := range children {
		nodes = append(nodes, child)
	}
	sort.Slice(nodes, func(i, j int) bool {
		switch sortMode {
		case pathSortName:
			return nodes[i].Name < nodes[j].Name
		case pathSortFolder:
			if nodes[i].IsDir != nodes[j].IsDir {
				return nodes[i].IsDir
			}
		}
		return pathNodeMore(nodes[i], nodes[j])
	})
	for _, node := range nodes {
		_, open := expanded[node.Path]
		*visible = append(*visible, pathTreeNode{
			Path:    node.Path,
			Name:    node.Name,
			Depth:   depth,
			IsDir:   node.IsDir,
			Open:    open,
			Adds:    node.Adds,
			Deletes: node.Deletes,
		})
		if node.IsDir && open {
			appendChildren(visible, node.Children, expanded, depth+1, sortMode)
		}
	}
}

func pathNodeMore(left, right *pathTreeBuildNode) bool {
	lc := left.Adds + left.Deletes
	rc := right.Adds + right.Deletes
	if lc == rc {
		return left.Name < right.Name
	}
	return lc > rc
}

func pathSortModeName(mode int) string {
	switch mode {
	case pathSortName:
		return "name"
	case pathSortFolder:
		return "folder"
	default:
		return "changes"
	}
}

func (m *tuiState) togglePath(path string) {
	if m.expandedPaths == nil {
		m.expandedPaths = map[string]struct{}{}
	}
	if _, ok := m.expandedPaths[path]; ok {
		delete(m.expandedPaths, path)
		m.status = "closed " + path
	} else {
		m.expandedPaths[path] = struct{}{}
		m.status = "opened " + path
	}
	m.clampCursor()
}

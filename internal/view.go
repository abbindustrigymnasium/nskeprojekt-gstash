package internal

import (
	"fmt"
	"strings"

	"gstash/internal/data"
)

// FileTreeNode represents a file or directory in the virtual tree
type FileTreeNode struct {
	Name     string                   `json:"name"`
	IsDir    bool                     `json:"isDir"`
	Size     int64                    `json:"size"`
	Children map[string]*FileTreeNode `json:"children,omitempty"`
}

// ViewFileTree builds the virtual filesystem tree for the given viewPath.
// viewPath may be empty (top-level). depth is advisory; internal can ignore it.
func ViewFileTree(viewPath string, depth int) (*FileTreeNode, error) {
	// Build full tree from metadata
	root := &FileTreeNode{
		Name:     "",
		IsDir:    true,
		Children: make(map[string]*FileTreeNode),
	}

	// Insert each VFSChild into trie
	for _, child := range data.Meta.VFSChildren {
		parts := strings.Split(child.Path, "/")
		node := root
		for i, part := range parts {
			if node.Children[part] == nil {
				node.Children[part] = &FileTreeNode{
					Name:     part,
					IsDir:    true,
					Children: make(map[string]*FileTreeNode),
				}
			}
			node = node.Children[part]
			// If leaf, mark as file and set size
			if i == len(parts)-1 {
				node.IsDir = false
				node.Size = child.Size
			}
		}
	}

	// Compute directory sizes bottom-up
	computeSizes(root)

	// If a subpath is requested, descend
	if viewPath != "" {
		parts := strings.Split(strings.Trim(viewPath, "/"), "/")
		sub := root
		for _, part := range parts {
			next := sub.Children[part]
			if next == nil {
				return nil, fmt.Errorf("path not found in VFS: %s", viewPath)
			}
			sub = next
		}
		// rename sub to last component
		sub.Name = parts[len(parts)-1]
		return sub, nil
	}

	// top level, name as empty or slash
	root.Name = viewPathOrRoot(viewPath)
	return root, nil
}

// computeSizes recursively sets directory Size to sum of children
func computeSizes(n *FileTreeNode) int64 {
	if !n.IsDir {
		return n.Size
	}
	var total int64
	for _, c := range n.Children {
		total += computeSizes(c)
	}
	n.Size = total
	return n.Size
}

// viewPathOrRoot returns display name for the root node
func viewPathOrRoot(p string) string {
	if p == "" {
		return "root"
	}
	return p
}

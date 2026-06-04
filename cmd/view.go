package cmd

import (
	"fmt"
	"gstash/internal"
	"sort"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var (
	// Color setups
	dirColor    = color.New(color.FgBlue, color.Bold)
	sizeColor   = color.New(color.FgCyan, color.Bold)
	fileColor   = color.New(color.FgWhite)
	headerColor = color.New(color.FgGreen, color.Bold)
)

var ViewCmd = &cobra.Command{
	Use:   "view [view path]",
	Short: "View the directory structure with sizes",
	Long: `View command displays a clean tree structure of directories and files with their sizes.
You can specify a depth to control how far the tree expands.`,
	Example: `  gstash view
  gstash view /home/user/projects
  gstash view --depth 5
  gstash view /home/user/documents -d 2`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		depth, _ := cmd.Flags().GetInt("depth")
		showHidden, _ := cmd.Flags().GetBool("all")
		sortBySize, _ := cmd.Flags().GetBool("size")
		
		viewPath := ""
		if len(args) == 1 {
			viewPath = args[0]
		}
		
		// Header message
		fmt.Println("╭─────────────────────────────────────────────────────────")
		fmt.Println("│ Directory Structure Scanner")
		fmt.Println("╰─────────────────────────────────────────────────────────")
		
		root, err := internal.ViewFileTree(viewPath, depth)
		if err != nil {
			return fmt.Errorf("failed to scan directory: %w", err)
		}
		
		// Calculate statistics
		totalSize := root.Size
		totalFiles := countFiles(root)
		totalDirs := countDirs(root) - 1 // Subtract 1 to not count the root itself
		
		// Create header box for root with size
		sizeStr := humanizeBytes(totalSize)
		boxWidth := len(root.Name) + len(sizeStr) + 4
		fmt.Println()
		fmt.Println("┌─" + strings.Repeat("─", boxWidth) + "─┐")
		fmt.Printf("│ ")
		dirColor.Printf("%s", root.Name)
		fmt.Printf(" (")
		sizeColor.Printf("%s", sizeStr)
		fmt.Printf(") │\n")
		fmt.Println("└─" + strings.Repeat("─", boxWidth) + "─┘")
		
		// Print the tree
		printTree(root, 0, depth, showHidden, sortBySize)
		
		// Print summary in a box
		fmt.Println()
		fmt.Println("┌───────────────────────┐")
		fmt.Println("│ Summary               │")
		fmt.Println("├───────────────────────┤")
		fmt.Printf("│ Total size: ")
		sizeColor.Printf("%-9s", sizeStr)
		fmt.Println(" │")
		fmt.Printf("│ Files:      %-9d │\n", totalFiles)
		fmt.Printf("│ Directories: %-9d│\n", totalDirs)
		fmt.Println("└───────────────────────┘")
		
		return nil
	},
}

func init() {
	ViewCmd.Flags().IntP("depth", "d", 3, "Maximum tree depth to display")
	ViewCmd.Flags().BoolP("all", "a", false, "Show hidden files and directories")
	ViewCmd.Flags().BoolP("size", "s", false, "Sort by size (largest first) instead of by name")
}

// printTree recursively prints the tree structure
func printTree(n *internal.FileTreeNode, level, maxDepth int, showHidden, sortBySize bool) {
	if level > maxDepth || (level > 0 && !showHidden && strings.HasPrefix(n.Name, ".")) {
		return
	}

	// Only process children from level 0
	if level == 0 {
		keys := getSortedKeys(n, sortBySize)
		for i, k := range keys {
			child := n.Children[k]
			if !showHidden && strings.HasPrefix(child.Name, ".") {
				continue
			}
			
			isLast := i == len(keys)-1
			
			// Print node
			prefix := "├── "
			if isLast {
				prefix = "└── "
			}
			
			fmt.Printf("%s", prefix)
			if child.IsDir {
				dirColor.Printf("%s", child.Name)
			} else {
				fileColor.Printf("%s", child.Name)
			}
			fmt.Printf(" (")
			sizeColor.Printf("%s", humanizeBytes(child.Size))
			fmt.Printf(")\n")
			
			// Print children with proper indentation
			printSubTree(child, 1, maxDepth, isLast, "", showHidden, sortBySize)
		}
	}
}

// printSubTree handles subtree printing with proper branch chars
func printSubTree(n *internal.FileTreeNode, level, maxDepth int, parentIsLast bool, prefix string, showHidden, sortBySize bool) {
	if level > maxDepth {
		return
	}
	
	// Skip hidden files/directories unless requested
	if !showHidden && strings.HasPrefix(n.Name, ".") {
		return
	}
	
	// Get and sort children
	keys := getSortedKeys(n, sortBySize)
	
	// Skip if no children or beyond max depth
	if len(keys) == 0 {
		return
	}
	
	// Calculate new prefix for children
	newPrefix := prefix
	if parentIsLast {
		newPrefix += "    "
	} else {
		newPrefix += "│   "
	}
	
	// Process all children
	for i, k := range keys {
		child := n.Children[k]
		
		// Skip hidden unless requested
		if !showHidden && strings.HasPrefix(child.Name, ".") {
			continue
		}
		
		isLast := i == len(keys)-1
		
		// Print node
		fmt.Printf("%s", newPrefix)
		if isLast {
			fmt.Printf("└── ")
		} else {
			fmt.Printf("├── ")
		}
		
		if child.IsDir {
			dirColor.Printf("%s", child.Name)
		} else {
			fileColor.Printf("%s", child.Name)
		}
		
		fmt.Printf(" (")
		sizeColor.Printf("%s", humanizeBytes(child.Size))
		fmt.Printf(")\n")
		
		// Recurse for children
		printSubTree(child, level+1, maxDepth, isLast, newPrefix, showHidden, sortBySize)
	}
}

// getSortedKeys returns sorted keys based on user preference
func getSortedKeys(n *internal.FileTreeNode, sortBySize bool) []string {
	if sortBySize {
		// Sort by size (largest first)
		type nodePair struct {
			key  string
			size int64
		}
		
		pairs := make([]nodePair, 0, len(n.Children))
		for k, child := range n.Children {
			pairs = append(pairs, nodePair{key: k, size: child.Size})
		}
		
		sort.Slice(pairs, func(i, j int) bool {
			return pairs[i].size > pairs[j].size
		})
		
		keys := make([]string, len(pairs))
		for i, pair := range pairs {
			keys[i] = pair.key
		}
		return keys
	} else {
		// Sort directories first, then files
		var dirs, files []string
		for k, child := range n.Children {
			if child.IsDir {
				dirs = append(dirs, k)
			} else {
				files = append(files, k)
			}
		}
		
		sort.Strings(dirs)
		sort.Strings(files)
		return append(dirs, files...)
	}
}

// humanizeBytes formats bytes into KB/MB/GB
func humanizeBytes(s int64) string {
	const unit = 1024
	if s < unit {
		return fmt.Sprintf("%d B", s)
	}
	
	div, exp := int64(unit), 0
	for n := s / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	
	return fmt.Sprintf("%.1f %cB", float64(s)/float64(div), "KMGTPE"[exp])
}

// countFiles returns the total number of files in the tree
func countFiles(n *internal.FileTreeNode) int {
	count := 0
	if !n.IsDir {
		count = 1
	}
	
	for _, child := range n.Children {
		count += countFiles(child)
	}
	
	return count
}

// countDirs returns the total number of directories in the tree
func countDirs(n *internal.FileTreeNode) int {
	count := 0
	if n.IsDir {
		count = 1
	}
	
	for _, child := range n.Children {
		if child.IsDir {
			count += countDirs(child)
		}
	}
	
	return count
}
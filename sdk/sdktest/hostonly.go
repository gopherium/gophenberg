// SPDX-License-Identifier: Apache-2.0

package sdktest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	// ruleHostOnly is the rule that no Go file of the plugin outside its test files refers to sdk.HostOnly.
	ruleHostOnly = "host-only"
	// fixHostOnly is the fix of a reference to sdk.HostOnly.
	fixHostOnly = "Take the fakes the plugin's tests need from sdktest, " +
		"and keep sdk.HostOnly out of every Go file that is not a _test.go file."
	// fixUnreadableGoFile is the fix of a Go file the kit cannot read, and so cannot check for sdk.HostOnly.
	fixUnreadableGoFile = "Make each Go file in the plugin's folder one the Go parser reads, " +
		"or move what is not Go out of the folder."
)

const (
	// sdkImportPath is the import path of the package plugins import from the SDK.
	sdkImportPath = "github.com/gopherium/gophenberg/sdk"
	// sdkPackageName is the name a file refers to the SDK by when it imports it under no other name.
	sdkPackageName = "sdk"
	// hostOnlyName is the name of the seal the SDK gives the site alone.
	hostOnlyName = "HostOnly"
)

// hostOnlyFindings returns the findings under host-only of each Go file of dir that is not a test file.
func hostOnlyFindings(dir string) []Finding {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var findings []Finding
	for _, entry := range entries {
		if isPluginGoFile(entry) {
			findings = append(findings, fileHostOnlyFindings(dir, entry)...)
		}
	}
	return findings
}

// isPluginGoFile reports whether entry is a Go file go build builds the plugin from, one that is not a test file.
func isPluginGoFile(entry os.DirEntry) bool {
	name := entry.Name()
	if entry.IsDir() || strings.IndexAny(name, "_.") == 0 {
		return false
	}
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

// fileHostOnlyFindings returns the findings under host-only of the Go file entry in dir.
func fileHostOnlyFindings(dir string, entry os.DirEntry) []Finding {
	name := entry.Name()
	fileSet := token.NewFileSet()
	file, err := syntaxTreeOf(fileSet, dir, entry)
	if err != nil {
		return []Finding{{
			Rule: ruleHostOnly, Problem: fmt.Sprintf("the kit cannot read %s as Go: %v", name, err), Fix: fixUnreadableGoFile,
		}}
	}
	finder := newHostOnlyFinder(fileSet, file)
	ast.Inspect(file, finder.visit)
	lines := make([]int, len(finder.positions))
	for i, position := range finder.positions {
		lines[i] = fileSet.Position(position).Line
	}
	findings := make([]Finding, 0, len(lines))
	for _, line := range slices.Compact(lines) {
		findings = append(findings, Finding{
			Rule: ruleHostOnly, Problem: fmt.Sprintf("%s:%d refers to sdk.HostOnly", name, line), Fix: fixHostOnly,
		})
	}
	return findings
}

// syntaxTreeOf returns the syntax tree of the Go file entry in dir, its positions noted in fileSet under its name.
func syntaxTreeOf(fileSet *token.FileSet, dir string, entry os.DirEntry) (*ast.File, error) {
	source, err := os.ReadFile(filepath.Join(dir, entry.Name()))
	if err != nil {
		return nil, err
	}
	return parser.ParseFile(fileSet, entry.Name(), source, parser.SkipObjectResolution)
}

// newHostOnlyFinder returns a finder with the objects go/types records for file type-checked alone, and its SDK names.
func newHostOnlyFinder(fileSet *token.FileSet, file *ast.File) *hostOnlyFinder {
	sdkPackage := fakeSDKPackage()
	typesInfo := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	config := types.Config{Importer: fakePackageImporter{sdkPackage: sdkPackage}, Error: func(error) {}}
	_, _ = config.Check(file.Name.Name, fileSet, []*ast.File{file}, typesInfo)
	return &hostOnlyFinder{
		typesInfo:      typesInfo,
		hostOnlyObject: sdkPackage.Scope().Lookup(hostOnlyName),
		sdkNames:       sdkNamesIn(file),
	}
}

// sdkNamesIn returns each name file imports the SDK under, "." for a dot import.
func sdkNamesIn(file *ast.File) []string {
	var names []string
	for _, spec := range file.Imports {
		if importPath, _ := strconv.Unquote(spec.Path.Value); importPath != sdkImportPath {
			continue
		}
		names = append(names, sdkPackageName)
		if spec.Name != nil {
			names[len(names)-1] = spec.Name.Name
		}
	}
	return names
}

// fakeSDKPackage returns a complete package at the SDK's import path that declares the type HostOnly alone.
func fakeSDKPackage() *types.Package {
	sdkPackage := types.NewPackage(sdkImportPath, sdkPackageName)
	hostOnlyTypeName := types.NewTypeName(token.NoPos, sdkPackage, hostOnlyName, nil)
	types.NewNamed(hostOnlyTypeName, types.NewStruct(nil, nil), nil)
	sdkPackage.Scope().Insert(hostOnlyTypeName)
	sdkPackage.MarkComplete()
	return sdkPackage
}

// fakePackageImporter answers sdkPackage for the SDK's import path and an empty package for every other path.
type fakePackageImporter struct {
	sdkPackage *types.Package
}

// Import returns sdkPackage for the SDK's import path, else an empty complete package named by importPath.
func (importer fakePackageImporter) Import(importPath string) (*types.Package, error) {
	if importPath == sdkImportPath {
		return importer.sdkPackage, nil
	}
	emptyPackage := types.NewPackage(importPath, importPath)
	emptyPackage.MarkComplete()
	return emptyPackage, nil
}

// hostOnlyFinder finds the references to sdk.HostOnly in one file that imports the SDK under sdkNames.
type hostOnlyFinder struct {
	typesInfo      *types.Info
	hostOnlyObject types.Object
	sdkNames       []string
	positions      []token.Pos
}

// visit notes node when it refers to sdk.HostOnly and reports whether ast.Inspect walks the nodes under it.
func (f *hostOnlyFinder) visit(node ast.Node) bool {
	switch node := node.(type) {
	case *ast.SelectorExpr:
		if f.isHostOnlySelector(node) {
			f.positions = append(f.positions, node.Pos())
		}
		ast.Inspect(node.X, f.visit)
		return false
	case *ast.Field:
		ast.Inspect(node.Type, f.visit)
		return false
	case *ast.Ident:
		if f.isHostOnlyIdentifier(node) {
			f.positions = append(f.positions, node.Pos())
		}
	}
	return true
}

// isHostOnlySelector reports whether selector uses HostOnly of the SDK, or names it in code go/types left unrecorded.
func (f *hostOnlyFinder) isHostOnlySelector(selector *ast.SelectorExpr) bool {
	if f.refersToHostOnly(selector.Sel) {
		return true
	}
	packageName, isIdentifier := selector.X.(*ast.Ident)
	if !isIdentifier {
		return false
	}
	if f.isRecorded(packageName) || f.isRecorded(selector.Sel) {
		return false
	}
	return selector.Sel.Name == hostOnlyName && slices.Contains(f.sdkNames, packageName.Name)
}

// isHostOnlyIdentifier reports whether identifier uses HostOnly of the SDK, or names it unrecorded under a dot import.
func (f *hostOnlyFinder) isHostOnlyIdentifier(identifier *ast.Ident) bool {
	if f.refersToHostOnly(identifier) {
		return true
	}
	if identifier.Name != hostOnlyName || f.isRecorded(identifier) {
		return false
	}
	return slices.Contains(f.sdkNames, ".")
}

// refersToHostOnly reports whether identifier uses HostOnly of the fake SDK package.
func (f *hostOnlyFinder) refersToHostOnly(identifier *ast.Ident) bool {
	return f.typesInfo.Uses[identifier] == f.hostOnlyObject
}

// isRecorded reports whether go/types recorded an object that identifier uses or defines.
func (f *hostOnlyFinder) isRecorded(identifier *ast.Ident) bool {
	_, isUse := f.typesInfo.Uses[identifier]
	_, isDefinition := f.typesInfo.Defs[identifier]
	return isUse || isDefinition
}

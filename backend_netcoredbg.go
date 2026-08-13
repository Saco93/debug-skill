package dap

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const netcoredbgInstallHint = "install netcoredbg with skills/debugging-code/scripts/install-netcoredbg.sh or set DAP_NETCOREDBG_PATH"

type netcoredbgBackend struct {
	stdio io.ReadWriteCloser
}

type stdioReadWriteCloser struct {
	reader io.ReadCloser
	writer io.WriteCloser
}

func (s *stdioReadWriteCloser) Read(p []byte) (int, error)  { return s.reader.Read(p) }
func (s *stdioReadWriteCloser) Write(p []byte) (int, error) { return s.writer.Write(p) }
func (s *stdioReadWriteCloser) Close() error {
	writerErr := s.writer.Close()
	readerErr := s.reader.Close()
	if writerErr != nil {
		return writerErr
	}
	return readerErr
}

type msbuildProperties struct {
	Properties map[string]string `json:"Properties"`
}

// FindNetcoredbg searches for the netcoredbg executable.
func FindNetcoredbg() string {
	if binary := os.Getenv("DAP_NETCOREDBG_PATH"); binary != "" {
		if info, err := os.Stat(binary); err == nil && !info.IsDir() {
			return binary
		}
	}

	if binary, err := exec.LookPath("netcoredbg"); err == nil {
		return binary
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	binaryName := "netcoredbg"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	binary := filepath.Join(home, ".dap-cli", "netcoredbg", binaryName)
	if info, err := os.Stat(binary); err == nil && !info.IsDir() {
		return binary
	}
	return ""
}

func (b *netcoredbgBackend) Spawn(port string) (*exec.Cmd, string, error) {
	binary := FindNetcoredbg()
	if binary == "" {
		return nil, "", fmt.Errorf("netcoredbg not found: %s", netcoredbgInstallHint)
	}

	cmd := exec.Command(binary, "--interpreter=vscode")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, "", fmt.Errorf("creating netcoredbg stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, "", fmt.Errorf("creating netcoredbg stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, "", fmt.Errorf("starting netcoredbg: %w", err)
	}

	b.stdio = &stdioReadWriteCloser{reader: stdout, writer: stdin}
	return cmd, "", nil
}

func (b *netcoredbgBackend) TransportMode() string         { return "stdio" }
func (b *netcoredbgBackend) Stdio() io.ReadWriteCloser     { return b.stdio }
func (b *netcoredbgBackend) AdapterID() string             { return "coreclr" }
func (b *netcoredbgBackend) StopOnEntryBreakpoint() string { return "" }

func (b *netcoredbgBackend) LaunchArgs(program string, stopOnEntry bool, args []string) (map[string]any, func(), error) {
	absProgram, err := filepath.Abs(program)
	if err != nil {
		return nil, nil, fmt.Errorf("resolving path: %w", err)
	}
	info, err := os.Stat(absProgram)
	if err != nil {
		return nil, nil, fmt.Errorf("stat C# program: %w", err)
	}
	if info.IsDir() {
		return nil, nil, fmt.Errorf("program must be a C# .cs source file, .csproj project, managed .dll, or executable: %s", absProgram)
	}

	cwd := filepath.Dir(absProgram)
	switch strings.ToLower(filepath.Ext(absProgram)) {
	case ".cs":
		project, err := findContainingCSharpProject(filepath.Dir(absProgram))
		if err != nil {
			return nil, nil, err
		}
		absProgram, err = buildCSharpProject(project)
		if err != nil {
			return nil, nil, err
		}
		cwd = filepath.Dir(project)
	case ".csproj":
		project := absProgram
		absProgram, err = buildCSharpProject(project)
		if err != nil {
			return nil, nil, err
		}
		cwd = filepath.Dir(project)
	}

	launchArgs := map[string]any{
		"request":             "launch",
		"program":             absProgram,
		"cwd":                 cwd,
		"stopAtEntry":         stopOnEntry,
		"console":             "internalConsole",
		"justMyCode":          false,
		"enableStepFiltering": false,
	}
	if len(args) > 0 {
		launchArgs["args"] = args
	}
	return launchArgs, nil, nil
}

func (b *netcoredbgBackend) RemoteAttachArgs(host string, port int) (map[string]any, error) {
	return nil, fmt.Errorf("netcoredbg remote DAP attach requires a target process ID, which --attach cannot provide; run the adapter locally and use --pid <PID> --backend netcoredbg")
}

func (b *netcoredbgBackend) PIDAttachArgs(pid int) (map[string]any, error) {
	return map[string]any{
		"request":            "attach",
		"processId":          pid,
		"justMyCode":         false,
		"requireExactSource": false,
	}, nil
}

func findContainingCSharpProject(startDir string) (string, error) {
	dir := startDir
	for {
		projects, err := filepath.Glob(filepath.Join(dir, "*.csproj"))
		if err != nil {
			return "", fmt.Errorf("searching for containing .csproj: %w", err)
		}
		switch len(projects) {
		case 1:
			return projects[0], nil
		case 0:
			// Continue with the parent directory.
		default:
			return "", fmt.Errorf("multiple .csproj files found in %s; pass the intended .csproj to dap debug", dir)
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", fmt.Errorf("no containing .csproj found for C# source under %s; pass a .csproj or build a .dll first", startDir)
}

func buildCSharpProject(project string) (string, error) {
	if _, err := exec.LookPath("dotnet"); err != nil {
		return "", fmt.Errorf("dotnet SDK not found on PATH: %w", err)
	}

	build := exec.Command("dotnet", "build", project, "--configuration", "Debug", "--nologo")
	build.Dir = filepath.Dir(project)
	if output, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("building C# project %s: %w\n%s", project, err, strings.TrimSpace(string(output)))
	}

	properties, err := queryMSBuildProperties(project, "")
	if err != nil {
		return "", err
	}
	outputType := properties["OutputType"]
	if outputType != "Exe" && outputType != "WinExe" {
		return "", fmt.Errorf("project %s has C# OutputType %q; dap can only launch executable projects", project, outputType)
	}
	targetPath := properties["TargetPath"]
	if targetPath == "" && properties["TargetFrameworks"] != "" {
		targetFramework := strings.Split(properties["TargetFrameworks"], ";")[0]
		properties, err = queryMSBuildProperties(project, targetFramework)
		if err != nil {
			return "", err
		}
		targetPath = properties["TargetPath"]
	}
	if targetPath == "" {
		return "", fmt.Errorf("dotnet build did not report TargetPath for %s", project)
	}
	if !filepath.IsAbs(targetPath) {
		targetPath = filepath.Join(filepath.Dir(project), targetPath)
	}
	if _, err := os.Stat(targetPath); err != nil {
		return "", fmt.Errorf("built C# target %s: %w", targetPath, err)
	}
	return filepath.Clean(targetPath), nil
}

func queryMSBuildProperties(project, targetFramework string) (map[string]string, error) {
	args := []string{
		"msbuild", project, "--nologo",
		"-getProperty:TargetPath",
		"-getProperty:TargetFramework",
		"-getProperty:TargetFrameworks",
		"-getProperty:OutputType",
		"-property:Configuration=Debug",
	}
	if targetFramework != "" {
		args = append(args, "-property:TargetFramework="+targetFramework)
	}
	query := exec.Command("dotnet", args...)
	query.Dir = filepath.Dir(project)
	output, err := query.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("querying C# build output for %s: %w\n%s", project, err, strings.TrimSpace(string(output)))
	}

	var result msbuildProperties
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, fmt.Errorf("parsing dotnet msbuild properties for %s: %w\n%s", project, err, strings.TrimSpace(string(output)))
	}
	return result.Properties, nil
}

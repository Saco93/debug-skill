package dap

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestResolveVenvPython_NoEnv(t *testing.T) {
	t.Setenv("VIRTUAL_ENV", "")
	if got := ResolveVenvPython(); got != "" {
		t.Errorf("ResolveVenvPython() = %q, want empty", got)
	}
}

func TestResolveVenvPython_MissingBinary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("VIRTUAL_ENV", dir)
	if got := ResolveVenvPython(); got != "" {
		t.Errorf("ResolveVenvPython() = %q, want empty (no python in venv)", got)
	}
}

// venvLayout returns the (binSubdir, preferredName, fallbackName) for the current
// OS's virtualenv layout. On Windows that's Scripts\python.exe etc.
func venvLayout() (string, string, string) {
	if runtime.GOOS == "windows" {
		return "Scripts", "python.exe", "python3.exe"
	}
	return "bin", "python3", "python"
}

func TestResolveVenvPython_FindsPreferred(t *testing.T) {
	dir := t.TempDir()
	sub, preferred, _ := venvLayout()
	binDir := filepath.Join(dir, sub)
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(binDir, preferred)
	if err := os.WriteFile(target, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIRTUAL_ENV", dir)
	got := ResolveVenvPython()
	wantAbs, _ := filepath.Abs(target)
	if got != wantAbs {
		t.Errorf("ResolveVenvPython() = %q, want %q", got, wantAbs)
	}
}

func TestResolveVenvPython_FallsBackToSecondary(t *testing.T) {
	dir := t.TempDir()
	sub, _, fallback := venvLayout()
	binDir := filepath.Join(dir, sub)
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(binDir, fallback)
	if err := os.WriteFile(target, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIRTUAL_ENV", dir)
	got := ResolveVenvPython()
	wantAbs, _ := filepath.Abs(target)
	if got != wantAbs {
		t.Errorf("ResolveVenvPython() = %q, want %q", got, wantAbs)
	}
}

func TestResolveVenvPython_PrefersPreferredOverFallback(t *testing.T) {
	dir := t.TempDir()
	sub, preferred, fallback := venvLayout()
	binDir := filepath.Join(dir, sub)
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	preferredPath := filepath.Join(binDir, preferred)
	fallbackPath := filepath.Join(binDir, fallback)
	for _, p := range []string{preferredPath, fallbackPath} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("VIRTUAL_ENV", dir)
	got := ResolveVenvPython()
	wantAbs, _ := filepath.Abs(preferredPath)
	if got != wantAbs {
		t.Errorf("ResolveVenvPython() = %q, want preferred %q", got, wantAbs)
	}
}

func TestResolvePythonFlag_AbsolutePath(t *testing.T) {
	dir := t.TempDir()
	py := filepath.Join(dir, "python3")
	if err := os.WriteFile(py, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := ResolvePythonFlag(py)
	if err != nil {
		t.Fatalf("ResolvePythonFlag(%q): %v", py, err)
	}
	if got != py {
		t.Errorf("got %q, want %q", got, py)
	}
}

func TestResolvePythonFlag_RelativePath(t *testing.T) {
	dir := t.TempDir()
	py := filepath.Join(dir, "python3")
	if err := os.WriteFile(py, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// chdir to tmp, pass relative path
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	got, err := ResolvePythonFlag("./python3")
	if err != nil {
		t.Fatalf("ResolvePythonFlag: %v", err)
	}
	if !filepath.IsAbs(got) {
		t.Errorf("expected absolute path, got %q", got)
	}
}

func TestResolvePythonFlag_NonexistentPath(t *testing.T) {
	_, err := ResolvePythonFlag("/definitely/not/a/real/python-xyz")
	if err == nil {
		t.Fatal("expected error for nonexistent path")
	}
}

func TestResolvePythonFlag_BareNameViaLookPath(t *testing.T) {
	// Use a name we know is on PATH — "sh" works on all Unix + a lot of Windows dev envs.
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
	got, err := ResolvePythonFlag("sh")
	if err != nil {
		t.Fatalf("ResolvePythonFlag(sh): %v", err)
	}
	if !filepath.IsAbs(got) {
		t.Errorf("expected absolute path from LookPath, got %q", got)
	}
}

func TestResolvePythonFlag_BareNameNotFound(t *testing.T) {
	_, err := ResolvePythonFlag("definitely-not-a-real-binary-xyz-123")
	if err == nil {
		t.Fatal("expected error for unknown bare name")
	}
}

func TestDetectBackend_CSharp(t *testing.T) {
	for _, program := range []string{"Program.cs", "Sample.csproj"} {
		backend := DetectBackend(program)
		if _, ok := backend.(*netcoredbgBackend); !ok {
			t.Errorf("DetectBackend(%s) = %T, want *netcoredbgBackend", program, backend)
		}
	}
}

func TestGetBackendByName_NetcoredbgAliases(t *testing.T) {
	for _, name := range []string{"netcoredbg", "coreclr"} {
		backend, err := GetBackendByName(name)
		if err != nil {
			t.Fatalf("GetBackendByName(%q): %v", name, err)
		}
		if _, ok := backend.(*netcoredbgBackend); !ok {
			t.Errorf("GetBackendByName(%q) = %T, want *netcoredbgBackend", name, backend)
		}
	}
}

func TestFindNetcoredbg_EnvironmentOverride(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "netcoredbg")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DAP_NETCOREDBG_PATH", binary)

	if got := FindNetcoredbg(); got != binary {
		t.Fatalf("FindNetcoredbg() = %q, want %q", got, binary)
	}
}

func TestNetcoredbgBackend_Metadata(t *testing.T) {
	backend := &netcoredbgBackend{}
	if got := backend.TransportMode(); got != "stdio" {
		t.Errorf("TransportMode() = %q, want stdio", got)
	}
	if got := backend.AdapterID(); got != "coreclr" {
		t.Errorf("AdapterID() = %q, want coreclr", got)
	}
	if got := backend.StopOnEntryBreakpoint(); got != "" {
		t.Errorf("StopOnEntryBreakpoint() = %q, want empty", got)
	}
}

func TestNetcoredbgBackend_LaunchArgsDLL(t *testing.T) {
	dll := filepath.Join(t.TempDir(), "Sample.dll")
	if err := os.WriteFile(dll, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	backend := &netcoredbgBackend{}
	launchArgs, cleanup, err := backend.LaunchArgs(dll, true, []string{"one", "two"})
	if err != nil {
		t.Fatalf("LaunchArgs: %v", err)
	}
	if cleanup != nil {
		t.Error("LaunchArgs returned unexpected cleanup function")
	}
	if got := launchArgs["program"]; got != dll {
		t.Errorf("program = %q, want %q", got, dll)
	}
	if got := launchArgs["cwd"]; got != filepath.Dir(dll) {
		t.Errorf("cwd = %q, want %q", got, filepath.Dir(dll))
	}
	if got := launchArgs["stopAtEntry"]; got != true {
		t.Errorf("stopAtEntry = %v, want true", got)
	}
	if got := launchArgs["args"]; !equalStrings(got, []string{"one", "two"}) {
		t.Errorf("args = %#v, want [one two]", got)
	}
}

func TestNetcoredbgBackend_LaunchArgsProject(t *testing.T) {
	if _, err := exec.LookPath("dotnet"); err != nil {
		t.Skip("dotnet not installed")
	}

	root := t.TempDir()
	project := filepath.Join(root, "Sample.csproj")
	csproj := `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>net10.0</TargetFramework>
  </PropertyGroup>
</Project>
`
	if err := os.WriteFile(project, []byte(csproj), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Program.cs"), []byte("System.Console.WriteLine(42);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	launchArgs, _, err := (&netcoredbgBackend{}).LaunchArgs(project, false, nil)
	if err != nil {
		t.Fatalf("LaunchArgs: %v", err)
	}
	target, ok := launchArgs["program"].(string)
	if !ok || filepath.Ext(target) != ".dll" {
		t.Fatalf("program = %#v, want built .dll path", launchArgs["program"])
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("built target %q: %v", target, err)
	}
}

func TestNetcoredbgBackend_LaunchArgsBuildsContainingProject(t *testing.T) {
	if _, err := exec.LookPath("dotnet"); err != nil {
		t.Skip("dotnet not installed")
	}

	root := t.TempDir()
	project := filepath.Join(root, "Sample.csproj")
	sourceDir := filepath.Join(root, "Features")
	if err := os.MkdirAll(sourceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "Program.cs")
	csproj := `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>net10.0</TargetFramework>
  </PropertyGroup>
</Project>
`
	if err := os.WriteFile(project, []byte(csproj), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("System.Console.WriteLine(42);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	backend := &netcoredbgBackend{}
	launchArgs, cleanup, err := backend.LaunchArgs(source, false, nil)
	if err != nil {
		t.Fatalf("LaunchArgs: %v", err)
	}
	if cleanup != nil {
		t.Error("LaunchArgs returned unexpected cleanup function")
	}
	target, ok := launchArgs["program"].(string)
	if !ok {
		t.Fatalf("program = %#v, want string", launchArgs["program"])
	}
	if filepath.Ext(target) != ".dll" {
		t.Errorf("program = %q, want a .dll", target)
	}
	if _, err := os.Stat(target); err != nil {
		t.Errorf("built target %q: %v", target, err)
	}
	if got := launchArgs["cwd"]; got != root {
		t.Errorf("cwd = %q, want %q", got, root)
	}
}

func TestNetcoredbgBackend_CSharpSourceRequiresProject(t *testing.T) {
	source := filepath.Join(t.TempDir(), "Program.cs")
	if err := os.WriteFile(source, []byte("Console.WriteLine(42);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := (&netcoredbgBackend{}).LaunchArgs(source, false, nil)
	if err == nil || !strings.Contains(err.Error(), "containing .csproj") {
		t.Fatalf("LaunchArgs error = %v, want containing .csproj error", err)
	}
}

func TestNetcoredbgBackend_RejectsLibraryProject(t *testing.T) {
	if _, err := exec.LookPath("dotnet"); err != nil {
		t.Skip("dotnet not installed")
	}

	root := t.TempDir()
	project := filepath.Join(root, "Library.csproj")
	csproj := `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup><TargetFramework>net10.0</TargetFramework></PropertyGroup>
</Project>
`
	if err := os.WriteFile(project, []byte(csproj), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Library.cs"), []byte("public class Library {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := (&netcoredbgBackend{}).LaunchArgs(project, false, nil)
	if err == nil || !strings.Contains(err.Error(), "OutputType") {
		t.Fatalf("LaunchArgs error = %v, want OutputType error", err)
	}
}

func TestNetcoredbgBackend_LaunchArgsMultiTargetProject(t *testing.T) {
	if _, err := exec.LookPath("dotnet"); err != nil {
		t.Skip("dotnet not installed")
	}

	root := t.TempDir()
	project := filepath.Join(root, "Multi.csproj")
	csproj := `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFrameworks>net9.0;net10.0</TargetFrameworks>
  </PropertyGroup>
</Project>
`
	if err := os.WriteFile(project, []byte(csproj), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Program.cs"), []byte("System.Console.WriteLine(42);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	launchArgs, _, err := (&netcoredbgBackend{}).LaunchArgs(project, false, nil)
	if err != nil {
		t.Fatalf("LaunchArgs: %v", err)
	}
	target, ok := launchArgs["program"].(string)
	if !ok || !strings.Contains(target, filepath.Join("net9.0", "Multi.dll")) {
		t.Fatalf("program = %#v, want first target framework output", launchArgs["program"])
	}
}

func TestNetcoredbgBackend_PIDAttachArgs(t *testing.T) {
	args, err := (&netcoredbgBackend{}).PIDAttachArgs(1234)
	if err != nil {
		t.Fatalf("PIDAttachArgs: %v", err)
	}
	if got := args["processId"]; got != 1234 {
		t.Errorf("processId = %v, want 1234", got)
	}
}

func TestNetcoredbgBackend_RemoteAttachUnsupported(t *testing.T) {
	_, err := (&netcoredbgBackend{}).RemoteAttachArgs("localhost", 4711)
	if err == nil || !strings.Contains(err.Error(), "--pid") {
		t.Fatalf("RemoteAttachArgs error = %v, want guidance to use --pid", err)
	}
}

func equalStrings(got any, want []string) bool {
	values, ok := got.([]string)
	if !ok || len(values) != len(want) {
		return false
	}
	for i := range values {
		if values[i] != want[i] {
			return false
		}
	}
	return true
}

// TestDebugpyBackend_SpawnUsesConfiguredPython verifies that debugpyBackend.python,
// when set, is the binary invoked by Spawn rather than "python3" from PATH.
func TestDebugpyBackend_SpawnUsesConfiguredPython(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "my-python")
	// Stub exits cleanly without printing "Listening" so waitForReady fails —
	// confirming the configured binary was executed (not some other python).
	script := "#!/bin/sh\nexit 0\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	b := &debugpyBackend{python: stub}
	_, _, err := b.Spawn(":0")
	if err == nil {
		t.Fatal("Spawn with stub python should fail (no Listening output)")
	}
	// The error should be about process exiting without reporting listen address,
	// proving the configured python was the one that ran.
	if want := "process exited without reporting listen address"; !strings.Contains(err.Error(), want) {
		t.Errorf("Spawn error = %q, want to contain %q", err.Error(), want)
	}
}

# Task 4 acceptance (DIA-003)
Wrote harness/acceptance/diagram_py_test.go (TestDIA003_PythonRepository), reusing diaSpec from diagram_go_test.go.
Run: cd harness && go test ./acceptance -run TestDIA003 -count=1
--- FAIL: TestDIA003_PythonRepository (0.02s)
    diagram_py_test.go:32: exit code = 2, want 0
        ERROR no diagram extractor for the stack of the repository (stack-py-app)
mise run lint:editorconfig: no finding.

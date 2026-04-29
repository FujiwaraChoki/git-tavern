package ci

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRunsOnPush(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{name: "scalar", body: "on: push\njobs: {}\n", want: true},
		{name: "sequence", body: "on: [push, pull_request]\njobs: {}\n", want: true},
		{name: "mapping", body: "on:\n  push:\n    branches: [main]\njobs: {}\n", want: true},
		{name: "not push", body: "on: [pull_request]\njobs: {}\n", want: false},
		{name: "missing", body: "jobs: {}\n", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var wf workflowFile
			if err := yaml.Unmarshal([]byte(tt.body), &wf); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got := runsOnPush(wf.On); got != tt.want {
				t.Fatalf("runsOnPush() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestExpandMatrixJob(t *testing.T) {
	j := job{
		Steps: []Step{{Name: "test ${{ matrix.node }}", Run: "node ${{ matrix.node }} on ${{ matrix.os }}"}},
		Strategy: strategy{Matrix: map[string][]any{
			"node": []any{"20", "22"},
			"os":   []any{"linux"},
		}},
	}
	jobs := expandMatrixJob("test", j)
	if len(jobs) != 2 {
		t.Fatalf("expandMatrixJob() produced %d jobs, want 2", len(jobs))
	}
	if jobs[0].Name != "test (node=20, os=linux)" || jobs[0].Steps[0].Run != "node 20 on linux" {
		t.Fatalf("first matrix job = %#v", jobs[0])
	}
	if jobs[1].Name != "test (node=22, os=linux)" || jobs[1].Steps[0].Name != "test 22" {
		t.Fatalf("second matrix job = %#v", jobs[1])
	}
}

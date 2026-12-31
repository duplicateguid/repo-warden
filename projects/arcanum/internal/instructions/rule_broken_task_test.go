package instructions

import (
	"slices"
	"testing"
)

func TestNamedTasksReadsCommandBlocksOnly(t *testing.T) {
	cases := []struct {
		name, text string
		want       []string
	}{
		{"untagged", "```\ntask a\n```", []string{"a"}},
		{"shell tags", "```sh\ntask a\n```\n~~~console\n$ task b\n~~~\n```{.bash}\ntask c\n```\n``` Shell title\ntask d\n```", []string{"a", "b", "c", "d"}},
		{"other tags", "```text\ntask description\n```\n```yaml\n task x\n```\n```md\n`task y`\n```", nil},
		{"a block quoted in another", "````md\n```sh\ntask a\n```\ntask b\n````\ntask c `task d`", []string{"d"}},
		{"a tagged fence does not close", "```sh\n```text\ntask a\n```", []string{"a"}},
		{"another character does not close", "~~~text\n```\ntask a\n~~~\n`task b`", []string{"b"}},
		{"a code span of three", "```task a```\n`task b`", []string{"a", "b"}},
		{"cd on its own line", "```sh\ntask a\ncd web\ntask b\n\ntask c\n```\n```sh\ntask d\n```", []string{"a", "d"}},
		{"cd with a continuation", "```sh\ncd web && \\\n  task a\n```", nil},
		{"cd home", "```sh\ncd\ntask a\n```", nil},
		{"cd in a span", "`cd web && task a` then `task b`", []string{"b"}},
		{"pushd with a task after it", "```sh\npushd docs && task gone\n```", nil},
		{"popd on its own line", "```sh\ntask a\npopd\ntask b\n```", []string{"a"}},
		{"pushd in a span", "`pushd docs && task a` then `task b`", []string{"b"}},
		{"pushd in a word", "```sh\nmypushd\ntask a\n```", []string{"a"}},
		{"not cd", "```sh\nabcd\ntask a\n```", []string{"a"}},
		{"windows line ends", "```sh\r\ncd web\r\n```\r\n`task b`\r\n", []string{"b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := namedTasks(tc.text); !slices.Equal(got, tc.want) {
				t.Errorf("tasks %q, want %q", got, tc.want)
			}
		})
	}
}

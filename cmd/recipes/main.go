// 一次性：给老蓝图的 buildings 字段补 recipe_ids（解析接口以前不返回这个字段，黑盒识别要用）。
//
// 输入：stdin 每行一个 JSON {"id": "...", "blueprint": "BLUEPRINT:..."}
// 输出：stdout 每行一个 JSON {"id": "...", "recipes": {"<item_id>": [recipe_id, ...]}}
//
// 用法（在 Go 仓库根目录）：
//
//	go run ./cmd/recipes < blueprints.jsonl > recipes.jsonl
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/dsp2b/dsp2b-go/internal/api/blueprint"
	"github.com/dsp2b/dsp2b-go/internal/service/blueprint_svc"
	bp "github.com/dsp2b/dsp2b-go/pkg/blueprint"
)

type in struct {
	ID        string `json:"id"`
	Blueprint string `json:"blueprint"`
}

type out struct {
	ID      string               `json:"id"`
	Recipes map[string][]int32   `json:"recipes"`
	Stack   *blueprint.StackInfo `json:"stack"`
	Err     string               `json:"err,omitempty"`
}

func main() {
	r := bufio.NewScanner(os.Stdin)
	r.Buffer(make([]byte, 0, 1024*1024), 64*1024*1024)
	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	enc := json.NewEncoder(w)
	// 写 stdout 失败（下游管道断了）没有继续的意义，直接退出
	must := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, "write stdout:", err)
			os.Exit(1)
		}
	}
	for r.Scan() {
		var v in
		if err := json.Unmarshal(r.Bytes(), &v); err != nil {
			must(enc.Encode(out{Err: err.Error()}))
			continue
		}
		b, err := bp.Decode(v.Blueprint)
		if err != nil {
			must(enc.Encode(out{ID: v.ID, Err: err.Error()}))
			continue
		}
		m := map[int16]map[int32]struct{}{}
		for _, bd := range b.Buildings {
			if bd.RecipeId == 0 {
				continue
			}
			if m[bd.ItemId] == nil {
				m[bd.ItemId] = map[int32]struct{}{}
			}
			m[bd.ItemId][int32(bd.RecipeId)] = struct{}{}
		}
		res := map[string][]int32{}
		for item, set := range m {
			ids := make([]int32, 0, len(set))
			for id := range set {
				ids = append(ids, id)
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			res[fmt.Sprint(item)] = ids
		}
		must(enc.Encode(out{ID: v.ID, Recipes: res, Stack: blueprint_svc.ComputeStack(b.Buildings)}))
	}
}

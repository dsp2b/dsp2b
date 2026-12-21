// 一次性：给老蓝图的 buildings 字段补 recipe_ids（解析接口以前不返回这个字段，黑盒识别要用）。
// 也提供 -batch 批量解析模式，输出新版解析结果与旧版产量计算结果（用于回填对比历史标签）。
//
// 用法（在 Go 仓库根目录）：
//
//	go run ./cmd/recipes < blueprints.jsonl > recipes.jsonl
//	go run ./cmd/recipes -batch < blueprints.jsonl > parsed.jsonl
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

type batchOut struct {
	ID     string                   `json:"id"`
	Parsed *blueprint.ParseResponse `json:"parsed,omitempty"`
	Error  string                   `json:"error,omitempty"`
}

func runBatch(ctx context.Context, r io.Reader, w io.Writer, svc blueprint_svc.BlueprintSvc) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1024*1024), 64*1024*1024)
	bw := bufio.NewWriter(w)
	defer bw.Flush()
	enc := json.NewEncoder(bw)

	for scanner.Scan() {
		var v in
		if err := json.Unmarshal(scanner.Bytes(), &v); err != nil {
			if err := enc.Encode(batchOut{Error: err.Error()}); err != nil {
				return err
			}
			continue
		}
		parsed, err := svc.Parse(ctx, &blueprint.ParseRequest{Blueprint: v.Blueprint})
		if err != nil {
			if err := enc.Encode(batchOut{ID: v.ID, Error: err.Error()}); err != nil {
				return err
			}
			continue
		}
		if err := enc.Encode(batchOut{
			ID:     v.ID,
			Parsed: parsed,
		}); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return bw.Flush()
}

func main() {
	batch := flag.Bool("batch", false, "批量解析模式：输出 {id, parsed, error}")
	dataDir := flag.String("data", "data", "游戏原型 JSON 文件所在目录")
	flag.Parse()

	if *batch {
		err := blueprint_svc.InitBlueprint(
			filepath.Join(*dataDir, "itemProtoSet.json"),
			filepath.Join(*dataDir, "recipeProtoSet.json"),
			filepath.Join(*dataDir, "techProtoSet.json"),
			filepath.Join(*dataDir, "signalProtoSet.json"),
		)
		if err != nil {
			fmt.Fprintln(os.Stderr, "init blueprint:", err)
			os.Exit(1)
		}
		if err := runBatch(context.Background(), os.Stdin, os.Stdout, blueprint_svc.Blueprint()); err != nil {
			fmt.Fprintln(os.Stderr, "batch:", err)
			os.Exit(1)
		}
		return
	}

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

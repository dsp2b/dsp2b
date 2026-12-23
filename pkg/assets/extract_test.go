package assets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dsp2b/dsp2b-go/pkg/utils"
)

// TestExtractProtoSets 数据提取步骤：把游戏里导出的 4 个 .dat 放到本目录后运行，
// 在 data/ 下生成 JSON 和图标。平时没有 .dat 文件，直接跳过
func TestExtractProtoSets(t *testing.T) {
	recipe, item, tech, signal := &RecipeProtoSet{}, &ItemProtoSet{}, &TechProtoSet{}, &SignalProtoSet{}
	for file, load := range map[string]func(string) error{
		"RecipeProtoSet.dat": recipe.Load,
		"ItemProtoSet.dat":   item.Load,
		"TechProtoSet.dat":   tech.Load,
		"SignalProtoSet.dat": signal.Load,
	} {
		if err := load(file); errors.Is(err, os.ErrNotExist) {
			t.Skipf("没有 %s，跳过数据提取", file)
		} else if err != nil {
			t.Fatalf("load %s: %v", file, err)
		}
	}

	// 提取图片
	_ = os.MkdirAll("data/icons/item_recipe", 0755)
	_ = os.MkdirAll("data/icons/tech", 0755)
	_ = os.MkdirAll("data/icons/signal", 0755)
	mvIcon := func(iconPath string) string {
		filename := filepath.Join("data/dsp/asset/", strings.ToLower(iconPath)+".png")
		// copy文件
		newFilename := strings.ToLower(utils.ToPathUnderline(iconPath))
		err := os.Link(filename, filepath.Join("data", newFilename+".png"))
		if err != nil {
			if !os.IsExist(err) {
				t.Fatalf("link err: %v", err)
			}
		}
		return newFilename
	}
	for k, v := range item.DataArray {
		if v.Proto.IconPath == "" {
			continue
		}
		item.DataArray[k].Proto.IconPath = mvIcon(item.DataArray[k].Proto.IconPath)
	}
	for k, v := range recipe.DataArray {
		if v.Proto.IconPath == "" {
			continue
		}
		recipe.DataArray[k].Proto.IconPath = mvIcon(recipe.DataArray[k].Proto.IconPath)
	}
	for k, v := range tech.DataArray {
		if v.Proto.IconPath == "" {
			continue
		}
		tech.DataArray[k].Proto.IconPath = mvIcon(tech.DataArray[k].Proto.IconPath)
	}
	for k, v := range signal.DataArray {
		if v.Proto.IconPath == "" {
			continue
		}
		signal.DataArray[k].Proto.IconPath = mvIcon(signal.DataArray[k].Proto.IconPath)
	}
	b, _ := json.MarshalIndent(recipe, "", "  ")
	_ = os.WriteFile("data/recipeProtoSet.json", b, 0644)

	b, _ = json.MarshalIndent(item, "", "  ")
	_ = os.WriteFile("data/itemProtoSet.json", b, 0644)

	b, _ = json.MarshalIndent(tech, "", "  ")
	_ = os.WriteFile("data/techProtoSet.json", b, 0644)

	b, _ = json.MarshalIndent(signal, "", "  ")
	_ = os.WriteFile("data/signalProtoSet.json", b, 0644)
}

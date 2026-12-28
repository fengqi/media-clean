package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsOrphanAsset(t *testing.T) {
	stems := map[string]bool{
		"[负负得正].land.of.broken.hearts.2024.web-dl.4k.hq.hevc.10bit.aac-cmctv": true,
	}
	cases := []struct {
		name string
		want bool
	}{
		{"[负负得正].Land.of.Broken.Hearts.2024.WEB-DL.4K.HQ.HEVC.10bit.AAC-CMCTV.nfo", false},
		{"[负负得正].Land.of.Broken.Hearts.2024.WEB-DL.4K.HQ.HEVC.10bit.AAC-CMCTV-clearlogo.png", false},
		{"[负负得正].Land.of.Broken.Hearts.2024.WEB-DL.4K.HQ.HEVC.10bit.AAC-CMCTV.poster.jpg", false},
		// 主视频已删：同前缀 release name 但视频不存在 -> 孤儿
		{"[奥德赛].The.Odyssey.2026.USA.UHD.BluRay.2160p.x265.10bit.HDR.DTS-HD.MA.5.1-CMCT.nfo", true},
		{"[奥德赛].The.Odyssey.2026.USA.UHD.BluRay.2160p.x265.10bit.HDR.DTS-HD.MA.5.1-CMCT.clearlogo.png", true},
		// 通用命名
		{"poster.jpg", true},
		{"movie.nfo", true},
		// 字幕标签剥离
		{"[负负得正].Land.of.Broken.Hearts.2024.WEB-DL.4K.HQ.HEVC.10bit.AAC-CMCTV.chs.srt", false},
		{"孤儿.孤儿.chs.srt", true},
	}
	for _, c := range cases {
		if got := isOrphanAsset(c.name, stems); got != c.want {
			t.Errorf("isOrphanAsset(%q) = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestStripSuffixes(t *testing.T) {
	if got := stripSuffixes("Movie 2024.clearlogo"); got != "Movie 2024" {
		t.Errorf("stripSuffixes = %q", got)
	}
	if got := stripSuffixes("Movie 2024-fanart"); got != "Movie 2024" {
		t.Errorf("stripSuffixes = %q", got)
	}
	if got := stripSuffixes("Movie.2024.discart"); got != "Movie.2024" {
		t.Errorf("stripSuffixes = %q", got)
	}
}

func TestScanRootAndDelete(t *testing.T) {
	root := t.TempDir()
	mk := func(rel string, content string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	// 正常：视频+元数据都在根目录
	mk("[负负得正].A-CMCTV.mp4", "v")
	mk("[负负得正].A-CMCTV.nfo", "n")
	mk("[负负得正].A-CMCTV-clearlogo.png", "p")
	// 正常：单目录有视频
	mk("[负负得正2].B-CMCTV/video.mkv", "v")
	// 残留：目录没视频
	mk("[欢迎来龙餐馆].C-CMCTV/movie.nfo", "n")
	mk("[欢迎来龙餐馆].C-CMCTV/poster.jpg", "p")
	// 残留：散落 nfo 没视频
	mk("[奥德赛].D-CMCT.nfo", "n")
	// 正常：嵌套目录有视频
	mk("[剧集].E/Season 1/ep01.mkv", "v")
	// 残留：季目录没视频
	mk("[剧集].E/Season 0/tvshow.nfo", "n")
	// tmdb 辅助目录：影片目录里主视频还在 -> 不动
	mk("100.Meters.2025.1080p.NF.WEB-DL.x264.DDP5.1-Nest@ADWeb/100.Meters.2025.1080p.NF.WEB-DL.x264.DDP5.1-Nest@ADWeb.mkv", "v")
	mk("100.Meters.2025.1080p.NF.WEB-DL.x264.DDP5.1-Nest@ADWeb/tmdb/tmdb.json", "x")
	// tmdb 辅助目录：媒体库根目录下 -> 不动
	mk("tmdb/tmdb.json", "x")
	// tmdb 辅助目录：所在影片目录主视频没了 -> 整个目录（含 tmdb）一起标记
	mk("[主视频没了].F/tmdb/tmdb.json", "x")
	// 蓝光原盘：BDMV/STREAM 有 m2ts 主视频，BACKUP/CLIPINF/META 不应被单独标记
	mk("A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits/BDMV/STREAM/00001.m2ts", "v")
	mk("A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits/BDMV/BACKUP/index.bdmv", "x")
	mk("A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits/BDMV/CLIPINF/x.clpi", "x")
	mk("A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits/BDMV/META/DL/info.xml", "x")
	mk("A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits/BDMV/index.bdmv", "x")
	mk("A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits/CERTIFICATE/id.bdmv", "x")
	// 原盘目录里的其他杂项目录（如 ANY!）也应随整个原盘一起排除
	mk("A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits/ANY!/junk.txt", "x")

	findings := scanRoot(root, nil, 0)
	paths := map[string]Finding{}
	for _, f := range findings {
		paths[f.Path] = f
	}

	want := map[string]bool{
		filepath.Join(root, "[欢迎来龙餐馆].C-CMCTV"):       true,
		filepath.Join(root, "[奥德赛].D-CMCT.nfo"):         true,
		filepath.Join(root, "[剧集].E") + string(os.PathSeparator) + "Season 0": true,
		filepath.Join(root, "[主视频没了].F"):                     true,
	}
	for p := range want {
		if _, ok := paths[p]; !ok {
			t.Errorf("期望发现 %q，实际发现 %d 项: %v", p, len(findings), func() []string {
				var s []string
				for k := range paths {
					s = append(s, k)
				}
				return s
			}())
		}
	}
	if len(findings) != 4 {
		for _, f := range findings {
			t.Logf("发现: %s (%s)", f.Path, f.Reason)
		}
		t.Errorf("期望 4 个残留项，实际 %d", len(findings))
	}
	// tmdb 目录和有主视频的影片目录都不应出现在结果里
	for _, keep := range []string{
		filepath.Join(root, "100.Meters.2025.1080p.NF.WEB-DL.x264.DDP5.1-Nest@ADWeb"),
		filepath.Join(root, "100.Meters.2025.1080p.NF.WEB-DL.x264.DDP5.1-Nest@ADWeb", "tmdb"),
		filepath.Join(root, "tmdb"),
		filepath.Join(root, "A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits"),
		filepath.Join(root, "A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits", "BDMV"),
		filepath.Join(root, "A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits", "BDMV", "BACKUP"),
		filepath.Join(root, "A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits", "BDMV", "CLIPINF"),
		filepath.Join(root, "A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits", "BDMV", "META"),
		filepath.Join(root, "A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits", "CERTIFICATE"),
		filepath.Join(root, "A.Man.Called.Ove.2015.USA.1080p.Blu-ray.AVC.DTS-HD.MA.5.1-BHYS@OurBits", "ANY!"),
	} {
		if _, ok := paths[keep]; ok {
			t.Errorf("不应被标记: %q", keep)
		}
	}

	// 删除安全校验：视频所在目录/文件必须拒绝
	if err := validateForDelete(filepath.Join(root, "[负负得正].A-CMCTV.mp4"), []string{root}); err == nil {
		t.Error("删除视频文件应被拒绝")
	}
	if err := validateForDelete(filepath.Join(root, "[负负得正2].B-CMCTV"), []string{root}); err == nil {
		t.Error("删除含视频目录应被拒绝")
	}
	if err := validateForDelete(filepath.Join(root, "[负负得正].A-CMCTV.nfo"), []string{root}); err == nil {
		t.Error("删除仍有归属的 nfo 应被拒绝")
	}
	// 媒体库外的路径拒绝
	if err := validateForDelete(filepath.Join(root, "[奥德赛].D-CMCT.nfo"), []string{"C:\\somewhere"}); err == nil {
		t.Error("媒体库外路径应被拒绝")
	}
	// 合法删除
	if err := validateForDelete(filepath.Join(root, "[欢迎来龙餐馆].C-CMCTV"), []string{root}); err != nil {
		t.Errorf("合法目录删除被误拒: %v", err)
	}
	if err := validateForDelete(filepath.Join(root, "[奥德赛].D-CMCT.nfo"), []string{root}); err != nil {
		t.Errorf("合法文件删除被误拒: %v", err)
	}
}

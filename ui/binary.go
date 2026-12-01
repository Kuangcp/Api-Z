package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"api-z/app"
)

// maxPreviewImageBytes keeps a huge download from being decoded into memory
// just for the inline preview.
const maxPreviewImageBytes = 64 << 20

func (ed *Editor) binaryView(c *ui.Context, snap app.SessionSnapshot) {
	t := c.Theme()
	name := snap.FileName
	if name == "" {
		name = "response.bin"
	}
	ed.ensureBinaryImage(snap)
	ui.Scroll(c).Grow(1).Children(func() {
		ui.Column(c).Padding(16).Gap(8).Children(func() {
			ui.Text(c, "二进制响应").FontSize(14).Bold()
			ui.Text(c, name).FontSize(13)
			if snap.ContentType != "" {
				ui.Text(c, snap.ContentType).FontSize(11.5).TextColor(t.TextMuted)
			}
			ui.Text(c, app.FormatBytes(snap.Bytes)).FontSize(11.5).TextColor(t.TextMuted)
			ui.Text(c, snap.SpoolPath).FontSize(11).TextColor(t.TextMuted).Selectable().
				Tooltip(snap.SpoolPath)
			ui.Row(c).Gap(8).Children(func() {
				if ui.Button(c, "保存到文件").Clicked() {
					ed.saveBinary(snap, name)
				}
				if ui.Button(c, "打开").Clicked() {
					ed.openBinary(snap, name)
				}
			})
			switch {
			case ed.binImage != nil:
				w, h := ui.ImageSize(ed.binImage)
				if w > 0 && h > 0 {
					const maxSide = 720.0
					if scale := min(maxSide/w, maxSide/h); scale < 1 {
						w, h = w*scale, h*scale
					}
					ui.Image(c, ed.binImage).Size(w, h)
				}
			case ed.binImageLoading:
				ui.Text(c, "图片加载中…").FontSize(11.5).TextColor(t.TextMuted)
			case ed.binImageErr != "":
				ui.Text(c, "图片预览失败: "+ed.binImageErr).FontSize(11.5).TextColor(t.TextMuted)
			}
		})
	})
}

// isImageResponse reports whether the downloaded body should be previewed as
// a picture. Decoding still decides: the type can lie.
func isImageResponse(snap app.SessionSnapshot) bool {
	ct := strings.ToLower(strings.TrimSpace(snap.ContentType))
	return strings.HasPrefix(ct, "image/")
}

// ensureBinaryImage decodes the spool once per response and keeps the result
// for binaryView. Decoding runs off the UI thread; a tester without a window
// decodes inline so the card is complete after one frame.
func (ed *Editor) ensureBinaryImage(snap app.SessionSnapshot) {
	source := snap.SpoolPath
	if !snap.Binary || !snap.Done || source == "" || !isImageResponse(snap) {
		ed.clearBinaryImage()
		return
	}
	if ed.binImageSource == source || ed.binImageLoadSrc == source {
		return
	}
	ed.binImage = nil
	ed.binImageErr = ""
	ed.binImageLoading = true
	ed.binImageLoadSrc = source
	id := ed.ID
	win := ed.root.win
	apply := func(img ui.ImageSource, err error) {
		if ed.binImageLoadSrc != source {
			return
		}
		ed.binImageLoading = false
		ed.binImageLoadSrc = ""
		ed.binImageSource = source
		if err != nil {
			ed.binImageErr = err.Error()
			ed.binImage = nil
			return
		}
		ed.binImage = img
		ed.binImageErr = ""
	}
	if win == nil {
		img, err := loadBinaryImage(source)
		apply(img, err)
		return
	}
	app.SafeGo("ui", func() {
		img, err := loadBinaryImage(source)
		win.Update(func() {
			if ed.root.editorByID(id) == nil {
				return
			}
			apply(img, err)
		})
	})
}

func (ed *Editor) clearBinaryImage() {
	ed.binImage = nil
	ed.binImageSource = ""
	ed.binImageLoading = false
	ed.binImageLoadSrc = ""
	ed.binImageErr = ""
}

func loadBinaryImage(path string) (ui.ImageSource, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxPreviewImageBytes {
		return nil, fmt.Errorf("图片过大（%s），超过 %s 预览上限", app.FormatBytes(info.Size()), app.FormatBytes(maxPreviewImageBytes))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ui.DecodeImage(data)
}

func (ed *Editor) saveBinary(snap app.SessionSnapshot, name string) {
	if snap.SpoolPath == "" {
		return
	}
	win := ed.root.win
	if win == nil {
		ed.root.err = "保存二进制响应失败: 没有窗口"
		return
	}
	app.SafeGo("ui", func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			Title:       "保存二进制响应",
			DefaultPath: name,
		})
		if err != nil || path == "" {
			return
		}
		if err := app.CopyFile(snap.SpoolPath, path); err != nil {
			win.Update(func() { ed.root.err = "保存二进制响应失败: " + err.Error() })
			return
		}
		win.Update(func() {
			ed.root.err = ""
			ed.root.status = "已保存二进制响应: " + path
		})
	})
}

func (ed *Editor) openBinary(snap app.SessionSnapshot, name string) {
	if snap.SpoolPath == "" {
		return
	}
	dir, err := os.MkdirTemp("", "api-z-binary-")
	if err != nil {
		ed.root.err = "打开二进制响应失败: " + err.Error()
		return
	}
	dst := filepath.Join(dir, filepath.Base(name))
	if err := app.CopyFile(snap.SpoolPath, dst); err != nil {
		ed.root.err = "打开二进制响应失败: " + err.Error()
		return
	}
	if err := mygo.Shell.OpenPath(dst); err != nil {
		ed.root.err = fmt.Sprintf("打开二进制响应失败: %v", err)
		return
	}
	ed.root.err = ""
}

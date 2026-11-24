package ui

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"

	"api-z/app"
)

const mcpDefaultHeaders = "Accept: application/json, text/event-stream\nContent-Type: application/json"

func mcpVirtualRequestID(folderID string, item app.MCPItem) string {
	sum := sha1.Sum([]byte(folderID + "|" + item.SyncKey()))
	return "mcp-" + hex.EncodeToString(sum[:8])
}

func mcpItemKindLabel(kind string) string {
	switch kind {
	case app.MCPKindTool:
		return "工具"
	case app.MCPKindResource:
		return "资源"
	case app.MCPKindResourceTemplate:
		return "模板"
	case app.MCPKindPrompt:
		return "提示词"
	default:
		return kind
	}
}

// openMCPItem opens (or reuses) the in-memory editor for a catalog leaf. The
// leaf is not a request row: only the folder binding and the catalog cache
// exist on disk/in memory.
func (r *Root) openMCPItem(folderID string, item app.MCPItem) {
	folder, ok := r.folderByID(folderID)
	if !ok {
		return
	}
	if _, ok := app.FolderMCPInfo(folder.MetaJSON); !ok {
		r.err = "该文件夹没有绑定 MCP"
		return
	}
	id := mcpVirtualRequestID(folderID, item)
	if cur := r.activeEditor(); cur != nil && cur.ID != id {
		r.saveEditor(cur)
	}
	for i, ed := range r.tabs {
		if ed.ID == id {
			r.active = i
			r.selected = id
			r.revealMCPItem(folderID, id)
			return
		}
	}
	cfg, _ := app.FolderMCPInfo(folder.MetaJSON)
	req := app.Request{
		ID:           id,
		CollectionID: folder.CollectionID,
		FolderID:     folder.ID,
		Name:         item.DisplayName(),
		Method:       "MCP",
		URL:          cfg.Endpoint,
		HeadersText:  mcpDefaultHeaders,
		BodyText:     item.DefaultBody(),
		MetaJSON:     app.MCPRequestMetaJSON(item.RequestConfig()),
	}
	ed := NewEditor(r, req)
	ed.Virtual = true
	ed.McpItem = item
	r.tabs = append(r.tabs, ed)
	r.active = len(r.tabs) - 1
	r.selected = id
	r.err = ""
	r.revealMCPItem(folderID, id)
}

func (r *Root) revealMCPItem(folderID, id string) {
	folder, ok := r.folderByID(folderID)
	if !ok {
		return
	}
	r.activateCollection(folder.CollectionID)
	r.expanded["c:"+folder.CollectionID] = true
	for parent := folder.ID; parent != ""; {
		r.expanded["f:"+parent] = true
		f, found := r.folderByID(parent)
		if !found {
			break
		}
		parent = f.ParentID
	}
	r.reveal = id
}

func (r *Root) mcpItemForID(id string) (string, app.MCPItem, bool) {
	for folderID, cat := range r.mcpCatalogs {
		for _, item := range cat.Items {
			if mcpVirtualRequestID(folderID, item) == id {
				return folderID, item, true
			}
		}
	}
	return "", app.MCPItem{}, false
}

// pruneVirtualTabs closes memory-only editors whose folder or catalog item no
// longer exists. Real tabs are handled by closeTabsForRemoved.
func (r *Root) pruneVirtualTabs() {
	kept := r.tabs[:0]
	for _, ed := range r.tabs {
		if ed.Virtual {
			if _, _, ok := r.mcpItemForID(ed.ID); !ok {
				if sess := r.sessions[ed.ID]; sess != nil {
					sess.Cancel()
					delete(r.sessions, ed.ID)
				}
				continue
			}
		}
		kept = append(kept, ed)
	}
	if len(kept) == len(r.tabs) {
		return
	}
	r.tabs = kept
	if r.active >= len(r.tabs) {
		r.active = len(r.tabs) - 1
	}
	if r.active < 0 {
		r.active = 0
	}
}

func (r *Root) forgetMCPFolder(folderID string) {
	delete(r.mcpCatalogs, folderID)
	r.mcpRev++
	r.mcpService.Drop(mcpFolderKey(folderID))
}

func (r *Root) mcpStatusLine(folderID string) string {
	cat, ok := r.mcpCatalogs[folderID]
	if !ok {
		return "未加载目录（右键文件夹 → 刷新 MCP 目录）"
	}
	return fmt.Sprintf("%d 个条目 · %s", len(cat.Items), cat.ProtocolVersion)
}

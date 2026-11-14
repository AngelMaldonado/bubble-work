package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/AngelMaldonado/bubble-work/internal/bubble"
	"github.com/AngelMaldonado/bubble-work/internal/i18n"
)

// addAttachmentTools registers the attachment tools.
func addAttachmentTools(tb *toolbox) {
	type attachListArg struct {
		Where string `json:"where" jsonschema:"project, idea, space (your My space) or inventory"`
		ID    string `json:"id,omitempty" jsonschema:"the project (id or slug) or the idea; space and inventory do not need it"`
	}
	add(tb, "Attachments", reads, "List attachments", &mcp.Tool{
		Name: "attachment_list",
		Description: "The attachments of a place: a project's `assets/`, the files of an inbox idea, " +
			"those of your My space or the inventory's images. Each one carries its `ref`, which is what " +
			"`attachment_read` takes.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachListArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		out, err := bubble.ListAttachments(c.app, c.auth, c.tree, in.Where, in.ID)
		if err != nil {
			return nil, nil, err
		}
		return jsonOut(out), nil, nil
	})

	type attachReadArg struct {
		Project   string `json:"project,omitempty" jsonschema:"with path: the project (id or slug)"`
		Path      string `json:"path,omitempty" jsonschema:"with project: assets/…, as the document cites it"`
		Idea      string `json:"idea,omitempty" jsonschema:"with file: the inbox idea"`
		File      string `json:"file,omitempty" jsonschema:"with idea: the name inbox_read gives"`
		Space     string `json:"space,omitempty" jsonschema:"a file of your My space (attachment_list where=space)"`
		Inventory string `json:"inventory,omitempty" jsonschema:"an inventory item or group with an image"`
	}
	add(tb, "Attachments", reads, "View attachment", &mcp.Tool{
		Name: "attachment_read",
		Description: "Lets you SEE an attachment: an image arrives as an image (reduced to 2000 px per side if it is " +
			"larger), a text (txt, csv, json, svg) as text. It always also brings a single-use download " +
			"command (10 minutes): if your harness does not show you the image, or it is a PDF, " +
			"download it and open it with your file tool. Say which: project+path, idea+file, space or inventory.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachReadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		ref := bubble.AttachRef{Project: in.Project, Path: in.Path, Idea: in.Idea, File: in.File, Space: in.Space, Inv: in.Inventory}
		url, a, err := bubble.DownloadLink(c.app, c.auth, c.tree, c.base, ref)
		if err != nil {
			return nil, nil, err
		}
		lang := bubble.InstanceLang(c.app)
		local := "/tmp/" + a.Name
		head := i18n.Sprintf(lang, "%s · %s · %s · %d bytes\nDownload (single use, 10 min): curl -fsSL -o %q %q\n",
			a.Where, a.Name, a.MIME, len(a.Bytes), local, url)
		res := &mcp.CallToolResult{}
		switch {
		case bubble.IsText(a):
			body := string(a.Bytes)
			const capText = 100 << 10
			if len(body) > capText {
				body = body[:capText] + "\n" + i18n.T(lang, "…(cut: download it to read it whole)")
			}
			res.Content = []mcp.Content{&mcp.TextContent{Text: head + "\n" + body}}
		default:
			if img, mt, ok := bubble.ForModel(a); ok {
				note := i18n.T(lang, "The image is below. If you cannot see it, download it and open it.")
				if len(img) != len(a.Bytes) {
					note = i18n.T(lang, "The image is below (reduced for the model; the download is the original). If you cannot see it, download it and open it.")
				}
				res.Content = []mcp.Content{
					&mcp.TextContent{Text: head + note},
					&mcp.ImageContent{Data: img, MIMEType: mt},
				}
			} else {
				res.Content = []mcp.Content{&mcp.TextContent{Text: head +
					i18n.Sprintf(lang, "Not sent inline (%s): download it and open it with your file tool.", a.MIME)}}
			}
		}
		return res, nil, nil
	})

	type attachUploadArg struct {
		Project string `json:"project,omitempty" jsonschema:"upload to this project's assets/ (id or slug), to cite it in a thread or in the wiki"`
		Idea    string `json:"idea,omitempty" jsonschema:"upload to the files of this inbox idea (images only)"`
		Space   bool   `json:"space,omitempty" jsonschema:"upload to your My space"`
		Note    string `json:"note,omitempty" jsonschema:"with space: attach it to this My space note"`
		Name    string `json:"name,omitempty" jsonschema:"the name it is saved under; empty = the file's"`
	}
	add(tb, "Attachments", adds, "Upload attachment", &mcp.Tool{
		Name: "attachment_upload",
		Description: "Gives a command to UPLOAD a file of yours with curl, without passing it through the conversation: " +
			"to a project's assets/, to an inbox idea or to your My space. The link works once and for 10 " +
			"minutes. Uploading to a project warms nothing: cite it afterwards in the thread's document with " +
			"document_edit (the curl response brings the markdown to cite it).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in attachUploadArg) (*mcp.CallToolResult, any, error) {
		c, err := from(ctx)
		if err != nil {
			return nil, nil, err
		}
		url, err := bubble.UploadLink(c.app, c.auth, c.base, bubble.UploadTarget{
			Project: in.Project, Idea: in.Idea, Space: in.Space, Note: in.Note, Name: in.Name})
		if err != nil {
			return nil, nil, err
		}
		return text(i18n.Sprintf(bubble.InstanceLang(c.app), "Upload the file with (single use, 10 min; replace PATH with the local path):\n"+
			"curl -fsS -F \"file=@PATH\" %q\n\nIt answers with a JSON: where it landed and, in a project, the markdown "+
			"to cite it (`markdown`).", url)), nil, nil
	})
}

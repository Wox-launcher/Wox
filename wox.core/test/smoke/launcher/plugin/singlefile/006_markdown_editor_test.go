//go:build wox_ui_smoke

package singlefile

import (
	"context"
	"testing"

	"wox/test/automationdriver"
	"wox/test/smoke"
	ui "wox/ui/runtime"
	"wox/ui/widget"
)

const editorFixture = `// {
//   "Id": "82baafaf-1f65-4003-a723-9519b68ef0e1",
//   "Name": "Markdown editor smoke",
//   "Version": "1.0.0",
//   "MinWoxVersion": "2.5.0",
//   "Runtime": "NODEJS",
//   "TriggerKeywords": ["smokeeditor"],
//   "SupportedOS": ["Windows", "Linux", "Macos"]
// }
module.exports.plugin={
 async init(ctx,params){this.api=params.API},
 async query(ctx){
   const api=this.api, folder=await api.GetDataFolder(ctx,{}), page=await api.ListSettings(ctx,{Prefix:"draft:"})
   if(!folder.Success || !page.Success) throw Error("storage unavailable")
   return {Results:[{Title:page.Items?.[0]?.Value || "Open Markdown editor",Icon:{ImageType:"emoji",ImageData:"📝"},Actions:[{Name:"Edit",Action:async(ctx)=>{
     const tree={version:1,root:{type:"markdown-editor",key:"readme",props:{label:"README",autofocus:true,onChange:{$handler:"save"}}}}
     const w=await api.CreateWindow(ctx,{Window:{Width:520,Height:320,Focusable:true,Presentation:"window"},Content:{Type:"woxview",Data:JSON.stringify(tree)},OnEvent:async(ctx,e)=>{
       if(e.Type==="closed" && e.Data?.Editors?.length) await api.SetSettings(ctx,{Items:[{Key:"draft:readme",Value:e.Data.Editors[0].Markdown.trim(),IsLocal:true}]})
     }})
     if(!w.Success) throw Error(w.ErrMsg)
     await w.Window.Show(ctx,{Activate:true})
   }}]}]}
 }
}`

// Exercise the real Node host, editable window, native close snapshot, and paginated storage read.
func Test006MarkdownEditor(t *testing.T) {
	writeSingleFilePlugin(t, "Wox.Plugin.MarkdownEditorSmoke.js", editorFixture)
	smoke.Case(t, func(ctx context.Context, client *automationdriver.Client) {
		smoke.ShowLauncher(t, ctx, client)
		snapshot := waitForPluginResult(t, ctx, client, "smokeeditor ", "Open Markdown editor")
		result, _ := resultByLabel(snapshot, "Open Markdown editor")
		if err := client.Perform(ctx, result.AutomationID, ui.AccessibilityActionActivate, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := client.WaitForWindowState(ctx, "plugin-window", func(s automationdriver.WindowState) bool { return s.Visible }); err != nil {
			t.Fatal(err)
		}
		if err := client.FocusInstance(ctx, "plugin-window"); err != nil {
			t.Fatal(err)
		}
		_, err := client.WaitFor(ctx, func(s widget.AutomationSnapshot) bool {
			for _, n := range s.Tree.Nodes {
				if n.Role == ui.AccessibilityRoleTextField && n.Focused {
					return true
				}
			}
			return false
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := client.EnterText(ctx, "Native editor 保存"); err != nil {
			t.Fatal(err)
		}
		if err := client.PressKey(ctx, ui.KeyEscape, 0); err != nil {
			t.Fatal(err)
		}
		if err := client.FocusInstance(ctx, "primary"); err != nil {
			t.Fatal(err)
		}
		smoke.ShowLauncher(t, ctx, client)
		waitForPluginResult(t, ctx, client, "smokeeditor ", "Native editor 保存")
	})
}

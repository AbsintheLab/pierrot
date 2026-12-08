use zed_extension_api::{self as zed, LanguageServerId, Result};

// Starts the Pierrot language server (server/lsp.js) with the Node binary that
// Zed provides, so the user does not need to install anything else.
struct PierrotExtension;

impl zed::Extension for PierrotExtension {
    fn new() -> Self {
        PierrotExtension
    }

    fn language_server_command(
        &mut self,
        _language_server_id: &LanguageServerId,
        _worktree: &zed::Worktree,
    ) -> Result<zed::Command> {
        Ok(zed::Command {
            command: zed::node_binary_path()?,
            args: vec!["server/lsp.js".to_string()],
            env: Default::default(),
        })
    }
}

zed::register_extension!(PierrotExtension);

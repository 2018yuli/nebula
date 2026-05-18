# VSIX Download

The Docker build expects the OpenAI ChatGPT VS Code extension VSIX in this
directory, but the extension package should not be committed to Git.

Download the extension from the official Visual Studio Marketplace or Open VSX,
then place the file here with the name expected by the build:

```sh
code-server/openai.chatgpt-0.4.78.vsix
```

If you use a different version or filename, pass it when building:

```sh
CHATGPT_VSIX=your-extension-file.vsix ./buildImage.sh
```

The Dockerfile copies the selected VSIX into the image as
`/opt/nebula/extensions/openai.chatgpt.vsix`.

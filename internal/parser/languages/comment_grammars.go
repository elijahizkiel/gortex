package languages

import sitter "github.com/zzet/gortex/internal/parser/tsitter"

func (e *BashExtractor) CommentGrammar() *sitter.Language       { return e.lang }
func (e *CExtractor) CommentGrammar() *sitter.Language          { return e.lang }
func (e *CppExtractor) CommentGrammar() *sitter.Language        { return e.lang }
func (e *CSharpExtractor) CommentGrammar() *sitter.Language     { return e.lang }
func (e *CSSExtractor) CommentGrammar() *sitter.Language        { return e.lang }
func (e *DartExtractor) CommentGrammar() *sitter.Language       { return e.lang }
func (e *DockerfileExtractor) CommentGrammar() *sitter.Language { return e.lang }
func (e *ElixirExtractor) CommentGrammar() *sitter.Language     { return e.lang }
func (e *GoExtractor) CommentGrammar() *sitter.Language         { return e.lang }
func (e *HCLExtractor) CommentGrammar() *sitter.Language        { return e.lang }
func (e *HTMLExtractor) CommentGrammar() *sitter.Language       { return e.lang }
func (e *JavaExtractor) CommentGrammar() *sitter.Language       { return e.lang }
func (e *JavaScriptExtractor) CommentGrammar() *sitter.Language { return e.lang }
func (e *JuliaExtractor) CommentGrammar() *sitter.Language      { return e.lang }
func (e *KotlinExtractor) CommentGrammar() *sitter.Language     { return e.lang }
func (e *LuaExtractor) CommentGrammar() *sitter.Language        { return e.lang }
func (e *LuauExtractor) CommentGrammar() *sitter.Language       { return e.lang }
func (e *MarkdownExtractor) CommentGrammar() *sitter.Language   { return e.lang }
func (e *MQLExtractor) CommentGrammar() *sitter.Language        { return e.lang }
func (e *OCamlExtractor) CommentGrammar() *sitter.Language      { return e.lang }
func (e *OrgModeExtractor) CommentGrammar() *sitter.Language    { return e.lang }
func (e *PascalExtractor) CommentGrammar() *sitter.Language     { return e.lang }
func (e *PHPExtractor) CommentGrammar() *sitter.Language        { return e.lang }
func (e *ProtobufExtractor) CommentGrammar() *sitter.Language   { return e.lang }
func (e *PythonExtractor) CommentGrammar() *sitter.Language     { return e.lang }
func (e *RExtractor) CommentGrammar() *sitter.Language          { return e.lang }
func (e *RubyExtractor) CommentGrammar() *sitter.Language       { return e.lang }
func (e *RustExtractor) CommentGrammar() *sitter.Language       { return e.lang }
func (e *ScalaExtractor) CommentGrammar() *sitter.Language      { return e.lang }
func (e *SQLExtractor) CommentGrammar() *sitter.Language        { return e.lang }
func (e *SwiftExtractor) CommentGrammar() *sitter.Language      { return e.lang }
func (e *TOMLExtractor) CommentGrammar() *sitter.Language       { return e.lang }
func (e *TypeScriptExtractor) CommentGrammar() *sitter.Language { return e.lang }
func (e *YAMLExtractor) CommentGrammar() *sitter.Language       { return e.lang }

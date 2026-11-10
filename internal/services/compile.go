package services

import "github.com/ViitoJooj/pierrot/internal/entities"

func CompileProject(root string, settings *entities.Settings) (*entities.BuildResult, error) {
	_, result, err := CompileSite(root, settings)
	return result, err
}

// CompileSite é o CompileProject que também devolve o projeto carregado
// (rotas e arquivos), para quem precisa saber que página vira qual URL.
func CompileSite(root string, settings *entities.Settings) (*entities.Project, *entities.BuildResult, error) {
	project, diags := Load(root, settings)
	diags = append(diags, Analyze(project)...)
	if err := JoinDiags(diags); err != nil {
		return nil, nil, err
	}
	result, diags := Build(project)
	if err := JoinDiags(diags); err != nil {
		return nil, nil, err
	}
	return project, result, nil
}

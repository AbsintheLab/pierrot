package services

import "github.com/ViitoJooj/pierrot/internal/entities"

func CompileProject(root string, settings *entities.Settings) (*entities.BuildResult, error) {
	project, diags := Load(root, settings)
	diags = append(diags, Analyze(project)...)
	if err := JoinDiags(diags); err != nil {
		return nil, err
	}
	result, diags := Build(project)
	if err := JoinDiags(diags); err != nil {
		return nil, err
	}
	return result, nil
}

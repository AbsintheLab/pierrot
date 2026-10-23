package commands_download_contracts

import "github.com/ViitoJooj/pierrot/internal/entities"

type DownloadContract interface {
	Download(root string, settings *entities.Settings) (*entities.LibResult, error)
}

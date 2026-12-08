package bubble

// A project's mascot, declared once (opdecl.go). REST only: drawing costs
// money and takes a minute, and an agent has no use for a picture of a
// project.

type avatarsIn struct {
	Workspace string `json:"workspace"`
}

type avatarCreateIn struct {
	Workspace string `json:"workspace"`
	// What to draw or change; empty for the first one, drawn from the name.
	Prompt string `json:"prompt,omitempty"`
	// The iteration to edit; empty draws a new one from the project's name.
	From string `json:"from,omitempty"`
}

type avatarIn struct {
	Avatar string `json:"avatar"`
}

type avatarChooseIn struct {
	Workspace string `json:"workspace"`
	// The iteration; empty goes back to the band icons.
	Avatar string `json:"avatar"`
}

func init() {
	Declare(Op[avatarsIn, AvatarList]{
		Routes: []string{"GET /api/workspaces/{workspace}/avatars"},
		Run: func(c Ctx, in avatarsIn) (AvatarList, error) {
			return Avatars(c.App, c.Auth, in.Workspace)
		},
	})

	Declare(Op[avatarCreateIn, AvatarIteration]{
		Routes: []string{"POST /api/workspaces/{workspace}/avatars"},
		Run: func(c Ctx, in avatarCreateIn) (AvatarIteration, error) {
			return AvatarCreate(c.App, c.Auth, in.Workspace, in.Prompt, in.From)
		},
	})

	Declare(Op[avatarIn, AvatarIteration]{
		Routes: []string{"POST /api/avatars/{avatar}/variants"},
		Run: func(c Ctx, in avatarIn) (AvatarIteration, error) {
			return AvatarVariants(c.App, c.Auth, in.Avatar)
		},
	})

	Declare(Op[avatarChooseIn, AvatarList]{
		Routes: []string{"POST /api/workspaces/{workspace}/avatar"},
		Run: func(c Ctx, in avatarChooseIn) (AvatarList, error) {
			return AvatarChoose(c.App, c.Auth, in.Workspace, in.Avatar)
		},
	})
}

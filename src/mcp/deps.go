package mcp

import "onepixel_backend/src/controllers"

// Deps are the controllers the MCP server's tools and resources call, the same ones the HTTP routes use.
type Deps struct {
	Urls  *controllers.UrlsController
	Users *controllers.UsersController
}

// NewDeps creates the controllers. Call it after the databases are set up.
func NewDeps() *Deps {
	return &Deps{
		Urls:  controllers.CreateUrlsController(),
		Users: controllers.CreateUsersController(),
	}
}

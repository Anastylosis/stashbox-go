package stashbox

import "context"

// FindSite returns the site with this id.
func (c *Client) FindSite(ctx context.Context, id string) (site *Site, found bool, err error) {
	return findOne[Site](ctx, c, "findSite", "id", "ID", siteFields, id)
}

// Sites returns every site.
func (c *Client) Sites(ctx context.Context) ([]Site, error) {
	return list[Site](ctx, c, "querySites", "sites", siteFields)
}

// FindSiteCategory returns the site category with this id.
func (c *Client) FindSiteCategory(ctx context.Context, id int) (category *SiteCategory, found bool, err error) {
	return findOne[SiteCategory](ctx, c, "findSiteCategory", "id", "Int", siteCategoryFields, id)
}

// SiteCategories returns every site category.
func (c *Client) SiteCategories(ctx context.Context) ([]SiteCategory, error) {
	return list[SiteCategory](ctx, c, "querySiteCategories", "site_categories", siteCategoryFields)
}

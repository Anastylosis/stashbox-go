package stashbox

import (
	"context"
	"errors"
	"fmt"
)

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

// SiteInput is a whole site: an update replaces everything but the icon.
type SiteInput struct {
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	URL         string     `json:"url,omitempty"`
	Regex       string     `json:"regex,omitempty"`
	ValidTypes  []SiteType `json:"valid_types"`
	CategoryID  int        `json:"category_id,omitempty"`
	Highlighted bool       `json:"highlighted"`
	// Favicon is a data URL with the icon. Nil leaves it alone, "" removes it.
	Favicon *string `json:"favicon,omitempty"`
}

func (s SiteInput) check(root string) error {
	if len(s.ValidTypes) == 0 {
		return fmt.Errorf("stashbox: %s: no valid types", root)
	}
	return notBlank(root, "name", s.Name)
}

// CreateSite adds a site; admins only. Name and ValidTypes are required.
func (c *Client) CreateSite(ctx context.Context, site SiteInput) (*Site, error) {
	if err := site.check("siteCreate"); err != nil {
		return nil, err
	}
	return mutateRecord[Site](ctx, c, "siteCreate", "SiteCreateInput", siteFields, site)
}

// UpdateSite replaces a site; admins only. A field left empty is cleared.
func (c *Client) UpdateSite(ctx context.Context, id string, site SiteInput) (*Site, error) {
	if err := errors.Join(site.check("siteUpdate"), notBlank("siteUpdate", "id", id)); err != nil {
		return nil, err
	}
	return mutateRecord[Site](ctx, c, "siteUpdate", "SiteUpdateInput", siteFields, struct {
		ID string `json:"id"`
		SiteInput
	}{id, site})
}

// DeleteSite removes a site; admins only.
func (c *Client) DeleteSite(ctx context.Context, id string) error {
	return c.destroy(ctx, "siteDestroy", "SiteDestroyInput", id)
}

// Favicon is an icon found on a web page.
type Favicon struct {
	URL string `json:"url"`
	// Image is the icon as a data URL, fit for [SiteInput].
	Image string `json:"image"`
}

const faviconFields = ` url image `

// FetchFavicons has the server look for icons on a web page; admins only.
func (c *Client) FetchFavicons(ctx context.Context, url string) ([]Favicon, error) {
	const root = "fetchSiteFavicons"
	if err := notBlank(root, "url", url); err != nil {
		return nil, err
	}
	return result[[]Favicon](ctx, c, root, `query($url: String!) { `+root+`(url: $url) {`+faviconFields+`} }`, map[string]any{"url": url}, root)
}

// SiteCategoryInput is a site category to create, or the changes to one: nil
// and empty fields are then left alone.
type SiteCategoryInput struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	SortOrder   *int   `json:"sort_order,omitempty"`
}

// CreateSiteCategory adds a site category; admins only. Name is required.
func (c *Client) CreateSiteCategory(ctx context.Context, category SiteCategoryInput) (*SiteCategory, error) {
	if err := notBlank("siteCategoryCreate", "name", category.Name); err != nil {
		return nil, err
	}
	return mutateRecord[SiteCategory](ctx, c, "siteCategoryCreate", "SiteCategoryCreateInput", siteCategoryFields, category)
}

// UpdateSiteCategory changes the fields of a site category that are set; admins only.
func (c *Client) UpdateSiteCategory(ctx context.Context, id int, category SiteCategoryInput) (*SiteCategory, error) {
	return mutateRecord[SiteCategory](ctx, c, "siteCategoryUpdate", "SiteCategoryUpdateInput", siteCategoryFields, struct {
		ID int `json:"id"`
		SiteCategoryInput
	}{id, category})
}

// DeleteSiteCategory removes a site category; admins only.
func (c *Client) DeleteSiteCategory(ctx context.Context, id int) error {
	return doInput(ctx, c, "siteCategoryDestroy", "SiteCategoryDestroyInput", map[string]any{"id": id})
}

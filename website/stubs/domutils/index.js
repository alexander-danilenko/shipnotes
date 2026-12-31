// cheerio, svgo and renderkid use css-select 5 or older. It calls isTag, which
// domutils 4 removed, and only domutils 4.1 has the security fixes. This adds
// isTag back. "domutils-4" is an alias for domutils in package.json.
// Delete it, with its entries in package.json, when cheerio uses domutils 4.
const isTag = ({ type }) => type === "tag" || type === "script" || type === "style";

module.exports = { ...require("domutils-4"), isTag };

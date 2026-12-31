// Docusaurus and html-webpack-plugin load html-minifier-terser, which has open
// vulnerabilities and no fixed version. This stand-in returns the HTML as it is.
// Delete it, with its entries in package.json, when they no longer need it.
exports.minify = async (html) => html;

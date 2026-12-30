import { themes } from "prism-react-renderer";

const repo = "https://github.com/alexander-danilenko/shipnotes";

/** @type {import("@docusaurus/types").Config} */
export default {
  title: "shipnotes",
  tagline: "Release notes from your git history",
  url: "https://alexander-danilenko.github.io",
  baseUrl: "/shipnotes/",
  favicon: "img/logo.svg",
  onBrokenLinks: "throw",
  onBrokenAnchors: "throw",
  // "detect": a .md file is plain Markdown, only .mdx files can hold React.
  markdown: { format: "detect", hooks: { onBrokenMarkdownLinks: "throw" } },
  themes: [["@easyops-cn/docusaurus-search-local", { hashed: true, indexBlog: false }]],
  presets: [["classic", {
    docs: { sidebarPath: "./sidebars.js", editUrl: `${repo}/edit/master/website/` },
    blog: false,
    theme: { customCss: "./src/css/custom.css" },
  }]],
  themeConfig: {
    colorMode: { respectPrefersColorScheme: true },
    navbar: {
      title: "shipnotes",
      logo: { src: "img/logo.svg", alt: "" }, // the title beside it already names the site
      items: [
        { type: "doc", docId: "index", label: "Documentation", position: "left" },
        { href: `${repo}/releases`, label: "Releases", position: "left" },
        { href: repo, label: "GitHub", position: "right" },
      ],
    },
    footer: { copyright: `Copyright © ${new Date().getFullYear()} <a href="https://github.com/alexander-danilenko">Alexander Danilenko</a>. MIT License.` },
    prism: { theme: themes.github, darkTheme: themes.oneDark, additionalLanguages: ["bash", "markup-templating", "django"] },
  },
};

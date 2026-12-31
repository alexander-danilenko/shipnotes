import Layout from "@theme/Layout";
import Link from "@docusaurus/Link";
import CodeBlock from "@theme/CodeBlock";
import useBaseUrl from "@docusaurus/useBaseUrl";
import CommitIcon from "@phosphor-icons/core/duotone/git-commit-duotone.svg";
import RulesIcon from "@phosphor-icons/core/duotone/funnel-duotone.svg";
import ConfigIcon from "@phosphor-icons/core/duotone/stack-duotone.svg";
import PlanIcon from "@phosphor-icons/core/duotone/kanban-duotone.svg";
import HotfixIcon from "@phosphor-icons/core/duotone/fire-duotone.svg";
import GateIcon from "@phosphor-icons/core/duotone/shield-check-duotone.svg";
import styles from "./index.module.css";

const log = `96d4ec6 it compiles, ship it
5f21b51 docs: explain once more why we never break userspace
67f011f fix: indent with 8-character tabs, as nature intended
a906f1c fix(mm): free the memory we forgot about in 1991
17dba74 feat: add /proc/coffee to report the caffeine level`;

const notes = `### Features
- \`17dba74\` feat: add /proc/coffee to report the caffeine level

### Fixes
- \`a906f1c\` fix(mm): free the memory we forgot about in 1991
- \`67f011f\` fix: indent with 8-character tabs, as nature intended

### Documentation
- \`5f21b51\` docs: explain once more why we never break userspace

### Ungrouped
- \`96d4ec6\` it compiles, ship it`;

// The same example, with its config, is in docs/release-list.md.
const jiraPlan = `PROJ-1  Login page
PROJ-2  Checkout crash
PROJ-9  Document the API`;

const jiraLog = `7f8d5c8 Update the logo
d34e998 PROJ-3 Add dark theme
438008c PROJ-2 Stop crash on empty cart
b0e7ee9 PROJ-1 Add login form`;

const jiraNotes = `### Changes
- \`b0e7ee9\` PROJ-1 Add login form
- \`438008c\` PROJ-2 Stop crash on empty cart
- \`7f8d5c8\` Update the logo

### Outside Release
- \`d34e998\` PROJ-3 Add dark theme

## Missing tickets
- PROJ-9 - Document the API`;

// The same workflow is in docs/github-actions.md: change both together.
const workflow = `name: Release notes
on:
  push:
    tags: ["v*"]
permissions:
  contents: write
jobs:
  release-notes:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0 # the full history and the tags
      - uses: actions/setup-go@v7
        with:
          go-version: stable
      - run: go install github.com/alexander-danilenko/shipnotes@latest
      # From the previous tag to the tag you pushed
      - run: shipnotes "$(git describe --tags --abbrev=0 HEAD^)" -o notes.md
      - run: gh release create "$GITHUB_REF_NAME" --notes-file notes.md
        env:
          GH_TOKEN: \${{ github.token }}`;

// Each selling point links to the docs page that proves it.
const points = [
  { Icon: CommitIcon, title: "Keep your commit style", page: "/docs/quickstart", text: "Conventional Commits, ticket keys, or a style only your team has. Conventional Commits work after one command, and every other style is a few rules away." },
  { Icon: RulesIcon, title: "Your rules, not ours", page: "/docs/routing", text: "Regex rules decide where each commit goes. Nothing is hard-coded, and a commit that matches no rule is still in the notes, so you see what you missed." },
  { Icon: ConfigIcon, title: "One config, any environment", page: "/docs/overrides", text: "Commit one file for the team and keep a local file for yourself. In CI, change any key for one run with an environment variable or an option." },
  { Icon: PlanIcon, title: "Compare the plan with the code", page: "/docs/release-list", text: "Connect Jira and see the gaps before your users do: planned tickets without a commit, and commits that nobody planned." },
  { Icon: HotfixIcon, title: "Hotfixes are not news twice", page: "/docs/already-shipped", text: "A fix that you cherry-picked into an earlier release is not new. The evidence is in git, so your notes can say it already shipped." },
  { Icon: GateIcon, title: "Stop a bad release", page: "/docs/ci-gate", text: "Turn your release rules into a CI check. The pipeline stops, and the log names the commit or ticket that caused it." },
];

export default function Home() {
  return (
    <Layout description="Release notes from git history, as Markdown or JSON">
      <main className={`container ${styles.page}`}>
        <h1><img src={useBaseUrl("/img/banner.svg")} width="1200" height="385" alt="shipnotes: git history to release notes, annotated with Jira status" /></h1>
        <p className={styles.lead}><code>shipnotes</code> groups the commits since your last release into the sections you define. It writes Markdown or JSON, with Jira status when you want it. In a monorepo, it can <Link to="/docs/range#select-commits-by-folder">select the commits of one project</Link>.</p>
        <div className={styles.install}>
          <CodeBlock language="bash">go install github.com/alexander-danilenko/shipnotes@latest</CodeBlock>
          <p>One binary, no runtime to install. No Go? <Link to="/docs/install">Download it</Link> for Linux, macOS or Windows.</p>
        </div>
        <div className={styles.actions}>
          <Link className="button button--primary button--lg" to="/docs/quickstart">Get started</Link>
          <Link className="button button--secondary button--lg" to="/docs/">Read the docs</Link>
        </div>

        <div className={styles.compare}>
          <CodeBlock title="git log --oneline" language="text">{log}</CodeBlock>
          <CodeBlock title="SHIPNOTES.md" language="markdown">{notes}</CodeBlock>
        </div>

        <div className={styles.points}>
          {points.map(({ Icon, title, page, text }) => (
            <section key={title}>
              <span className={styles.icon}><Icon aria-hidden="true" /></span>
              <h2><Link to={page}>{title}</Link></h2>
              <p>{text}</p>
            </section>
          ))}
        </div>

        <section className={styles.feature}>
          <h2>What did you plan, and what did you ship?</h2>
          <p className={styles.lead}>Give <code>shipnotes</code> a Jira query for the release. <code>PROJ-9</code> was planned, but nobody worked on it. <code>PROJ-3</code> was not planned, but it ships.</p>
          <div className={styles.compare}>
            <div>
              <CodeBlock title="Planned in Jira for 1.1.0" language="text">{jiraPlan}</CodeBlock>
              <CodeBlock title="git log --oneline" language="text">{jiraLog}</CodeBlock>
            </div>
            <CodeBlock title="SHIPNOTES.md" language="markdown">{jiraNotes}</CodeBlock>
          </div>
          <Link to="/docs/release-list">See the config for this example</Link>
        </section>

        <section className={styles.feature}>
          <h2>Publish the notes with every tag</h2>
          <p className={styles.lead}>Copy this GitHub Actions workflow. When you push a <code>v*</code> tag, it writes the notes and creates the GitHub release.</p>
          <CodeBlock title=".github/workflows/release-notes.yml" language="yaml">{workflow}</CodeBlock>
          <Link to="/docs/github-actions">See how it works, and how to check pull requests</Link>
        </section>

        <section className={styles.feature}>
          <h2>Kudos</h2>
          <div className={styles.kudos}>
            <p><strong><Link to="https://git-cliff.org/">git-cliff</Link></strong> showed how good a changelog generator can be, and it inspired this project. <code>shipnotes</code> is not a fork: it is written from scratch in Go. If you do not need Jira or a release gate, take a look at git-cliff too.</p>
            <p><strong><Link to="https://reneefrench.blogspot.com/">Renee French</Link></strong> designed the Go gopher. License: <Link to="https://creativecommons.org/licenses/by/4.0/">CC BY 4.0</Link>.</p>
            <p><strong><Link to="https://github.com/golang-samples/gopher-vector">Takuya Ueda</Link></strong> drew the gopher as a vector image. Our captain uses its head, with a cap and a pipe added. License: <Link to="https://creativecommons.org/licenses/by/3.0/">CC BY 3.0</Link>.</p>
            <p><strong><Link to="https://phosphoricons.com/">Phosphor</Link></strong> made the icons on this page. License: MIT.</p>
          </div>
        </section>
      </main>
    </Layout>
  );
}

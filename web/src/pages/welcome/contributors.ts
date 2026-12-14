import readmeMarkdown from "../../../../README.md?raw";

import { parseContributors } from "./contributors-parse";

const contributorAvatarModules = import.meta.glob("../../../../assets/user-*", {
    eager: true,
    import: "default",
    query: "?url",
}) as Record<string, string>;

export type { WelcomeContributor } from "./contributors-parse";

const normalizedReadmeMarkdown = readmeMarkdown.replaceAll("影策", "ISaint");

export const welcomeContributors = parseContributors(normalizedReadmeMarkdown, (avatarPath) => contributorAvatarModules[`../../../../${avatarPath}`]);

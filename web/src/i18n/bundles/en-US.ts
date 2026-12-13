import { enUS } from "../messages/en-US";
import { personalAppearanceMessages } from "../personal-appearance-messages";
import { personalAvatarMessages } from "../personal-avatar-messages";
import { membershipMessages } from "../membership-messages";
import { enUS as create } from "../messages/areas/create/en-US";
import { enUS as library } from "../messages/areas/library/en-US";
import { enUS as account } from "../messages/areas/account/en-US";
import { enUS as canvasPage } from "../messages/areas/canvasPage/en-US";
import { enUS as canvasA } from "../messages/areas/canvasA/en-US";
import { enUS as canvasB } from "../messages/areas/canvasB/en-US";
import { enUS as canvasC } from "../messages/areas/canvasC/en-US";
import { enUS as drama } from "../messages/areas/drama/en-US";
import { enUS as ecommerce } from "../messages/areas/ecommerce/en-US";

export const bundle = {
    ...enUS,
    personalAppearance: personalAppearanceMessages["en-US"],
    personalAvatar: personalAvatarMessages["en-US"],
    membership: membershipMessages["en-US"],
    create,
    library,
    account,
    canvasPage,
    canvasA,
    canvasB,
    canvasC,
    drama,
    ecommerce,
};

import { jaJP } from "../messages/ja-JP";
import { personalAppearanceMessages } from "../personal-appearance-messages";
import { personalAvatarMessages } from "../personal-avatar-messages";
import { membershipMessages } from "../membership-messages";
import { jaJP as create } from "../messages/areas/create/ja-JP";
import { jaJP as library } from "../messages/areas/library/ja-JP";
import { jaJP as account } from "../messages/areas/account/ja-JP";
import { jaJP as canvasPage } from "../messages/areas/canvasPage/ja-JP";
import { jaJP as canvasA } from "../messages/areas/canvasA/ja-JP";
import { jaJP as canvasB } from "../messages/areas/canvasB/ja-JP";
import { jaJP as canvasC } from "../messages/areas/canvasC/ja-JP";
import { jaJP as drama } from "../messages/areas/drama/ja-JP";
import { jaJP as ecommerce } from "../messages/areas/ecommerce/ja-JP";

export const bundle = {
    ...jaJP,
    personalAppearance: personalAppearanceMessages["ja-JP"],
    personalAvatar: personalAvatarMessages["ja-JP"],
    membership: membershipMessages["ja-JP"],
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

import { zhCN } from "../messages/zh-CN";
import { personalAppearanceMessages } from "../personal-appearance-messages";
import { personalAvatarMessages } from "../personal-avatar-messages";
import { membershipMessages } from "../membership-messages";
import { zhCN as create } from "../messages/areas/create/zh-CN";
import { zhCN as library } from "../messages/areas/library/zh-CN";
import { zhCN as account } from "../messages/areas/account/zh-CN";
import { zhCN as canvasPage } from "../messages/areas/canvasPage/zh-CN";
import { zhCN as canvasA } from "../messages/areas/canvasA/zh-CN";
import { zhCN as canvasB } from "../messages/areas/canvasB/zh-CN";
import { zhCN as canvasC } from "../messages/areas/canvasC/zh-CN";
import { zhCN as drama } from "../messages/areas/drama/zh-CN";
import { zhCN as ecommerce } from "../messages/areas/ecommerce/zh-CN";

export const bundle = {
    ...zhCN,
    personalAppearance: personalAppearanceMessages["zh-CN"],
    personalAvatar: personalAvatarMessages["zh-CN"],
    membership: membershipMessages["zh-CN"],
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

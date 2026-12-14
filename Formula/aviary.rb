# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.190'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.190/aviary_v1.0.190_darwin_arm64.tar.gz'
      sha256 '9e353d06234023f68a77c2e88973a45b9375fb669c1e2df900191260fd48b086'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.190/aviary_v1.0.190_darwin_amd64.tar.gz'
      sha256 'fa3d2cba8f47c3b7e8758dd3ab3ea7f769b388d607b5f0629406ace726772058'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.190/aviary_v1.0.190_linux_arm64.tar.gz'
      sha256 '8b0f093020b32cdbffd08982659777a37f061160a1a1a0205e73833af317b406'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.190/aviary_v1.0.190_linux_amd64.tar.gz'
      sha256 '7c5cae452c54a891232a1262c3fcde26d93a395cbea1d94136ab3fb07a347d6d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

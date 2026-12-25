# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.308'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.308/aviary_v1.0.308_darwin_arm64.tar.gz'
      sha256 '578ca0e1cc69f177070ea56d3e5c5ae926cf40e107c2c955d2d281ea25f5d7e7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.308/aviary_v1.0.308_darwin_amd64.tar.gz'
      sha256 '0a0a6e2370ae8ac0c47a177ca579f88612e7b3546b1b9e5525b395cb7831436a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.308/aviary_v1.0.308_linux_arm64.tar.gz'
      sha256 '619ccd2d2f1a1107475abfe3994b60ab12196b43ab598a74ba049571b34e23c0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.308/aviary_v1.0.308_linux_amd64.tar.gz'
      sha256 '92d63f0c91970e4ab73de463113fa085cf334d6a45a2ba73d5860094d0cbd0ca'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.85'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.85/aviary_v1.0.85_darwin_arm64.tar.gz'
      sha256 '45fab2e071fb82756f7db5d03f2c9cad9ee2216257283b5d7111a57a07b53044'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.85/aviary_v1.0.85_darwin_amd64.tar.gz'
      sha256 '4d5e05ac201696e27705237be6a42c05d1b9b1325357dd7178670e03d6bf7e61'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.85/aviary_v1.0.85_linux_arm64.tar.gz'
      sha256 '59c1626394592883ace48931851555932cb907fd9255c24e71519051a1ebd34a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.85/aviary_v1.0.85_linux_amd64.tar.gz'
      sha256 '480555674a3a747dc3e75ab2ce066fb43c4b87b68eeb92926b7e0d50629b9c9a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

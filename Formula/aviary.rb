# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.337'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.337/aviary_v1.0.337_darwin_arm64.tar.gz'
      sha256 '0b7fc9d922a85f49585e7d0061227418ede9b6dce11922cac1f81bdad50e9790'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.337/aviary_v1.0.337_darwin_amd64.tar.gz'
      sha256 'ce4243d1d59466e62c7af672389f51a5e029998c4316331c402145ddbba8516b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.337/aviary_v1.0.337_linux_arm64.tar.gz'
      sha256 '722fbd240b0282c7643491da72574a9b01b2869a15a05cc980c86e6548bc7430'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.337/aviary_v1.0.337_linux_amd64.tar.gz'
      sha256 '29626f12f484af0b687ea7e3a1f1ccb2290237a60726d604d750c91ad5c02311'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

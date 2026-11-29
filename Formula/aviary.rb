# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.26'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.26/aviary_v1.0.26_darwin_arm64.tar.gz'
      sha256 '48efcd84da3a2a9b24e9143eacc801c2281cec6ff2f6faff5bb05c8cae122b78'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.26/aviary_v1.0.26_darwin_amd64.tar.gz'
      sha256 '4dc95ff7208ac0b621113b584a91a2ae1d4e8166575418462885fe72ff2929ac'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.26/aviary_v1.0.26_linux_arm64.tar.gz'
      sha256 '2b88fb59ae4775ec8f52e21cf1b67f155154ace2b8f722be45dd56fac6b57de6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.26/aviary_v1.0.26_linux_amd64.tar.gz'
      sha256 '1e63912c0d7f34d3232950960de29cdcf0adcb0d398c813aa880755b45e9d9d7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

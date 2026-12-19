# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.221'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.221/aviary_v1.0.221_darwin_arm64.tar.gz'
      sha256 '6446fdefc637d421a7f6a6a8387dd822a47d37ea48893d0954e5fb9d6e42db52'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.221/aviary_v1.0.221_darwin_amd64.tar.gz'
      sha256 '4b5140b93c48c213b636f5fb781bae8071fc9714810a01d5eb5a8746442c4c56'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.221/aviary_v1.0.221_linux_arm64.tar.gz'
      sha256 'e6f0dd9b572945fbb44288e82d324cd87980838374ba3ec5ed7e88e549c356a2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.221/aviary_v1.0.221_linux_amd64.tar.gz'
      sha256 'fddb5fdcd2038499bcca447f0dc04b76f7db917a916cf80e48ec3c8595e18f24'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

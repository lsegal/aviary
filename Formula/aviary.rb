# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.328'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.328/aviary_v1.0.328_darwin_arm64.tar.gz'
      sha256 'c45a2c445054b770f8423d90743abac7f59fa15e5eb8b94784fc27a1c6d39f4d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.328/aviary_v1.0.328_darwin_amd64.tar.gz'
      sha256 'c41d2712af82a21f1c6a5a4e4b0be6836c5192cc0639216f614fb81b56a71566'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.328/aviary_v1.0.328_linux_arm64.tar.gz'
      sha256 '9842e462152519cb47d32c35e0f6dc6914b198bbc74a7e0dbfabdad613e00473'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.328/aviary_v1.0.328_linux_amd64.tar.gz'
      sha256 '0d67f9f87d6f950ac154e49a6323420c243f6392d30feddd9b460e39e02e4823'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

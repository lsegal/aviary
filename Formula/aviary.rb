# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.359'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.359/aviary_v1.0.359_darwin_arm64.tar.gz'
      sha256 'b604075fceb2f799c48c2833e9082a7c3b682cf53ace5eb565db266136bc120e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.359/aviary_v1.0.359_darwin_amd64.tar.gz'
      sha256 '4187fcb585619e8fa6d5a6f285a5ce8a77027e56ad2c2f7539c22a5c098ab5f3'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.359/aviary_v1.0.359_linux_arm64.tar.gz'
      sha256 'de223446b4c86c4a23bf322cc7f05a56129e9da3b678d0055b5178ae40ddfde0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.359/aviary_v1.0.359_linux_amd64.tar.gz'
      sha256 'b311149f5336a07725df3fe16b5b213f4bb66b3c34c8e5c37edddef38916b25d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

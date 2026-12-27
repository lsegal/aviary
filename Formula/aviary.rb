# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.327'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.327/aviary_v1.0.327_darwin_arm64.tar.gz'
      sha256 '4463220a4a41c04dad1da12e7360c641b0643b7fc0b287bd43ab6a67630a5acb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.327/aviary_v1.0.327_darwin_amd64.tar.gz'
      sha256 'a9797929dfd8dc2d536c175c0a7f89fe312b4f829fe3a46929cb3deec904244a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.327/aviary_v1.0.327_linux_arm64.tar.gz'
      sha256 '064e4a518f72ac942be38a862502d702173f6347d62d343a94b4b49bc8aa6f24'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.327/aviary_v1.0.327_linux_amd64.tar.gz'
      sha256 'b6962e96fea94c772222e4823e0973151bfe77e86f4d36362981c6848b375fc7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

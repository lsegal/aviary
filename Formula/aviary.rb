# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.152'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.152/aviary_v1.0.152_darwin_arm64.tar.gz'
      sha256 '5dd1e122704747e39e4f898b8ee6f91dc17bcb3295efc44f5215234c91290710'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.152/aviary_v1.0.152_darwin_amd64.tar.gz'
      sha256 '62b13eb0aabb72116e87d0332a9fae50d900ec74ce9b41e7b51e30885532b6e9'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.152/aviary_v1.0.152_linux_arm64.tar.gz'
      sha256 '80c3cf9847c2895eebd4c8d39f28a4fccf98a017e3401ef655f227a9e5e1881a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.152/aviary_v1.0.152_linux_amd64.tar.gz'
      sha256 'a72604c91a5c7f13ff8697daf4d9c035c540d7126473d36dfba58bec77fa025e'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

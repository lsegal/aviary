# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.246'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.246/aviary_v1.0.246_darwin_arm64.tar.gz'
      sha256 'cb6151440640c3aa23bbf15adf8b6da6921c6429fcdd172f71ae43f2509ca350'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.246/aviary_v1.0.246_darwin_amd64.tar.gz'
      sha256 '643d5dd95f3507fda9bea0e227f5e41023b9662f020b5c04d6bafb6024418349'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.246/aviary_v1.0.246_linux_arm64.tar.gz'
      sha256 '6b72403d7e660cb6ec6a363da69ffdfbdde5ca68a4dc48b9e0720e749ddfe377'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.246/aviary_v1.0.246_linux_amd64.tar.gz'
      sha256 'bd7baba82aecad081f80b3da06fdac752f3a48fbc37ea7f932482d6f6abd37f1'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end

# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.180'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.180/aviary_v1.0.180_darwin_arm64.tar.gz'
      sha256 'b788c9a91605bff49bb6d2d8a33d926c7f54276c36862a6636771e10c50daa27'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.180/aviary_v1.0.180_darwin_amd64.tar.gz'
      sha256 'd3f56c54b0cf93725b6c0d47760aecd5518e739a15dee50c7631fa6ec2a20eff'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.180/aviary_v1.0.180_linux_arm64.tar.gz'
      sha256 '02bf139c49ce63c19ae2242d17348691d98b1c96183d49d8b84e2f19acee7e5b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.180/aviary_v1.0.180_linux_amd64.tar.gz'
      sha256 '7238d307a15618cdfc4be2e49d65802776c24d1ea54aee1346d52bdcdfde147f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
